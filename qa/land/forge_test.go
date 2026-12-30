package land

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

type call struct {
	name string
	args []string
}

// script answers each Runner call in turn and records it.
type script struct {
	calls []call
	out   [][]byte
	err   error
}

func (s *script) run(name string, args ...string) ([]byte, error) {
	s.calls = append(s.calls, call{name, args})
	if s.err != nil {
		return nil, s.err
	}
	if len(s.out) == 0 {
		return nil, nil
	}
	o := s.out[0]
	s.out = s.out[1:]
	return o, nil
}

func newForge(s *script) *ExecForge {
	return &ExecForge{Repo: "owner/repo", URL: "https://example.test/owner/repo.git", Run: s.run}
}

func TestBranchHeadReadsTheRemoteNotALocalRef(t *testing.T) {
	s := &script{out: [][]byte{[]byte(merge + "\trefs/heads/" + branch + "\n")}}
	sha, found, err := newForge(s).BranchHead(branch)
	if err != nil || !found || sha != merge {
		t.Fatalf("got %q %v %v", sha, found, err)
	}
	want := call{"git", []string{"ls-remote", "--heads", "https://example.test/owner/repo.git", "refs/heads/" + branch}}
	if !reflect.DeepEqual(s.calls[0], want) {
		t.Fatalf("called %v, want %v", s.calls[0], want)
	}
}

func TestABranchTheRemoteDoesNotHoldIsNotFound(t *testing.T) {
	s := &script{out: [][]byte{nil}}
	_, found, err := newForge(s).BranchHead(branch)
	if err != nil || found {
		t.Fatalf("found=%v err=%v", found, err)
	}
}

func TestAnUnreadableBranchAnswerIsAFailure(t *testing.T) {
	s := &script{out: [][]byte{[]byte("garbage\n")}}
	_, _, err := newForge(s).BranchHead(branch)
	refusal(t, err, "unexpected ls-remote line")
}

func TestABranchAnswerForAnotherRefIsAFailure(t *testing.T) {
	s := &script{out: [][]byte{[]byte(merge + "\trefs/heads/other\n")}}
	_, _, err := newForge(s).BranchHead(branch)
	refusal(t, err, "unexpected ls-remote line")
}

func TestLsRemoteFailureIsReturned(t *testing.T) {
	s := &script{err: errors.New("network down")}
	_, _, err := newForge(s).BranchHead(branch)
	refusal(t, err, "network down")
}

func TestCheckRunsAreReadByShaAndParsed(t *testing.T) {
	s := &script{out: [][]byte{[]byte("go-qa / Scope\tcompleted\tsuccess\ngo-qa / go-qa (ubuntu-24.04)\tin_progress\t\n")}}
	runs, err := newForge(s).CheckRuns(merge)
	if err != nil {
		t.Fatal(err)
	}
	want := []CheckRun{
		{Name: "go-qa / Scope", Status: "completed", Conclusion: "success"},
		{Name: "go-qa / go-qa (ubuntu-24.04)", Status: "in_progress"},
	}
	if !reflect.DeepEqual(runs, want) {
		t.Fatalf("got %v, want %v", runs, want)
	}
	if s.calls[0].name != "gh" || !strings.Contains(strings.Join(s.calls[0].args, " "), "--hostname github.com") || !strings.Contains(strings.Join(s.calls[0].args, " "), "repos/owner/repo/commits/"+merge+"/check-runs") {
		t.Fatalf("not a read of the sha's check runs: %v", s.calls[0])
	}
}

func TestNoCheckRunsIsAnEmptyListNotAnError(t *testing.T) {
	runs, err := newForge(&script{out: [][]byte{nil}}).CheckRuns(merge)
	if err != nil || len(runs) != 0 {
		t.Fatalf("got %v %v", runs, err)
	}
}

func TestAMalformedCheckRunLineIsAFailure(t *testing.T) {
	_, err := newForge(&script{out: [][]byte{[]byte("only-a-name\n")}}).CheckRuns(merge)
	refusal(t, err, "unexpected check run line")
}

func TestGhFailureIsReturned(t *testing.T) {
	_, err := newForge(&script{err: errors.New("rate limited")}).CheckRuns(merge)
	refusal(t, err, "rate limited")
}

func TestThePushTakesItsCredentialFromGhForThatPushAlone(t *testing.T) {
	answer := "To u\n \t" + merge + ":refs/heads/main\t" + older[:7] + ".." + merge[:7] + "\nDone\n"
	s := &script{out: [][]byte{[]byte(answer)}}
	line, err := newForge(s).PushMain(merge)
	if err != nil {
		t.Fatal(err)
	}
	if want := older[:7] + ".." + merge[:7] + " -> main"; line != want {
		t.Fatalf("line %q, want %q", line, want)
	}
	want := call{"git", []string{
		"-c", "credential.helper=",
		"-c", "credential.helper=!gh auth git-credential",
		"push", "--porcelain", "https://example.test/owner/repo.git", merge + ":refs/heads/main",
	}}
	if !reflect.DeepEqual(s.calls[0], want) {
		t.Fatalf("called %v, want %v", s.calls[0], want)
	}
}

func TestAPushThatMovesNothingIsAFailure(t *testing.T) {
	answer := "To u\n=\t" + merge + ":refs/heads/main\t[up to date]\nDone\n"
	_, err := newForge(&script{out: [][]byte{[]byte(answer)}}).PushMain(merge)
	refusal(t, err, "did not move")
}

func TestAPushAnswerWithoutMainIsAFailure(t *testing.T) {
	_, err := newForge(&script{out: [][]byte{[]byte("Done\n")}}).PushMain(merge)
	refusal(t, err, "unexpected push answer")
}

func TestAFailedPushIsReturned(t *testing.T) {
	_, err := newForge(&script{err: errors.New("rejected")}).PushMain(merge)
	refusal(t, err, "rejected")
}

func TestTheRealRunnerReturnsOutputAndNamesAFailure(t *testing.T) {
	out, err := ExecRunner("git", "version")
	if err != nil || !strings.HasPrefix(string(out), "git version") {
		t.Fatalf("got %q %v", out, err)
	}
	_, err = ExecRunner("git", "rev-parse", "--verify", "no-such-rev-for-land")
	refusal(t, err, "fatal")

	// git diff says why it exits 1 on its standard output, never on its standard error.
	dir := t.TempDir()
	one, two := filepath.Join(dir, "one"), filepath.Join(dir, "two")
	for path, text := range map[string]string{one: "before\n", two: "said-on-stdout\n"} {
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	_, err = ExecRunner("git", "diff", "--no-index", one, two)
	refusal(t, err, "said-on-stdout")

	_, err = ExecRunner("echo", "hello")
	refusal(t, err, "not a command land runs")
}
