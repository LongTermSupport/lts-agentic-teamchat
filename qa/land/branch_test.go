package land

import (
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"
)

const freshBranch = "ci/land-fresh"

func TestBranchPushesTheMergeToANameTheRemoteDoesNotHold(t *testing.T) {
	f := &Fake{}
	line, err := Branch(f, merge, freshBranch)
	if err != nil || line != "new -> "+freshBranch {
		t.Fatalf("line %q, err %v", line, err)
	}
	if want := []string{merge + " " + freshBranch}; !reflect.DeepEqual(f.Branched, want) {
		t.Fatalf("branched %v, want %v", f.Branched, want)
	}
	if len(f.Pushed) != 0 {
		t.Fatalf("main was pushed: %v", f.Pushed)
	}
}

// A name the remote holds is refused whatever it holds, the merge itself included, and the
// refusal names the sha there.
func TestBranchRefusesANameTheRemoteHolds(t *testing.T) {
	for _, held := range []string{older, merge} {
		f := &Fake{Heads: map[string]string{freshBranch: held}}
		_, err := Branch(f, merge, freshBranch)
		refusal(t, err, "exists on the remote at "+held)
		if len(f.Branched) != 0 {
			t.Fatalf("branched %v", f.Branched)
		}
	}
}

func TestBranchPushesOnlyAFullShaToALandingName(t *testing.T) {
	for _, tc := range []struct{ sha, branch, says string }{
		{"", freshBranch, "no sha"},
		{merge[:7], freshBranch, "full commit sha"},
		{merge, "", "no branch"},
		{merge, "main", "ci/land-"},
		{merge, "ci/other", "ci/land-"},
		{merge, "ci/land-", "ci/land-"},
		{merge, "ci/land-x:refs/heads/main", "ci/land-"},
		{merge, "ci/land-x y", "ci/land-"},
	} {
		f := &Fake{}
		_, err := Branch(f, tc.sha, tc.branch)
		refusal(t, err, tc.says)
		if len(f.Branched) != 0 {
			t.Fatalf("%q %q: branched %v", tc.sha, tc.branch, f.Branched)
		}
	}
}

func TestBranchFailsWhenTheRemoteCannotBeReadOrRefusesThePush(t *testing.T) {
	f := &Fake{HeadsErr: errors.New("unreachable")}
	_, err := Branch(f, merge, freshBranch)
	refusal(t, err, "unreachable")
	if len(f.Branched) != 0 {
		t.Fatalf("branched %v", f.Branched)
	}
	_, err = Branch(&Fake{PushErr: errors.New("rejected")}, merge, freshBranch)
	refusal(t, err, "rejected")
}

func TestTheBranchPushCreatesTheNameAndNothingElse(t *testing.T) {
	ref := "refs/heads/" + freshBranch
	s := &script{out: [][]byte{[]byte("To u\n*\t" + merge + ":" + ref + "\t[new branch]\nDone\n")}}
	line, err := newForge(s).PushBranch(merge, freshBranch)
	if err != nil || line != "[new branch] -> "+freshBranch {
		t.Fatalf("line %q, err %v", line, err)
	}
	// The empty expected value makes the remote refuse the push when the name exists by then.
	want := call{"git", []string{
		"-c", "credential.helper=",
		"-c", "credential.helper=!gh auth git-credential",
		"push", "--porcelain", "--force-with-lease=" + ref + ":",
		"https://example.test/owner/repo.git", merge + ":" + ref,
	}}
	if !reflect.DeepEqual(s.calls[0], want) {
		t.Fatalf("called %v, want %v", s.calls[0], want)
	}
}

func TestABranchPushThatCreatesNothingIsAFailure(t *testing.T) {
	ref := "refs/heads/" + freshBranch
	for answer, says := range map[string]string{
		"To u\n=\t" + merge + ":" + ref + "\t[up to date]\nDone\n":                   "not created",
		"To u\n \t" + merge + ":" + ref + "\t" + older[:7] + ".." + merge[:7] + "\n": "not created",
		"Done\n": "unexpected push answer",
	} {
		_, err := newForge(&script{out: [][]byte{[]byte(answer)}}).PushBranch(merge, freshBranch)
		refusal(t, err, says)
	}
	_, err := newForge(&script{err: errors.New("stale info")}).PushBranch(merge, freshBranch)
	refusal(t, err, "stale info")
}

// git itself, against a temporary bare repository: a name that exists is not moved, even by a
// commit that descends from the one it holds, which a plain push would accept. This is the name
// taken between the read of the remote and the push.
func TestTheBranchPushDoesNotMoveAnExistingBranchOfARealRemote(t *testing.T) {
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	for _, who := range []string{"GIT_AUTHOR", "GIT_COMMITTER"} {
		t.Setenv(who+"_NAME", "test")
		t.Setenv(who+"_EMAIL", "test@example.test")
	}
	// A git hook hands its children its own repository in these; Setenv puts them back.
	for _, name := range []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_COMMON_DIR", "GIT_OBJECT_DIRECTORY", "GIT_INDEX_FILE"} {
		t.Setenv(name, "")
		if err := os.Unsetenv(name); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(t.TempDir())
	remote := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		out, err := ExecRunner("git", args...)
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-q", "--bare", remote)
	git("init", "-q")
	const emptyTree = "4b825dc642cb6eb9a060e54bf8d69288fbee4904"
	first := git("commit-tree", emptyTree, "-m", "one")
	second := git("commit-tree", emptyTree, "-p", first, "-m", "two")
	forge := &ExecForge{URL: remote, Run: ExecRunner}
	held := func() string {
		t.Helper()
		head, found, err := forge.BranchHead(freshBranch)
		if err != nil || !found {
			t.Fatalf("found %v, err %v", found, err)
		}
		return head
	}
	if _, err := forge.PushBranch(first, freshBranch); err != nil {
		t.Fatal(err)
	}
	if got := held(); got != first {
		t.Fatalf("created at %s, want %s", got, first)
	}
	_, err := forge.PushBranch(second, freshBranch)
	refusal(t, err, "stale info")
	if got := held(); got != first {
		t.Fatalf("the branch moved to %s from %s", got, first)
	}
	_, err = forge.PushBranch(first, freshBranch)
	refusal(t, err, "not created")
}

func TestBranchVerbPushesTheMergeAndNeedsNoRequiredFile(t *testing.T) {
	f := &Fake{}
	var o, e strings.Builder
	if code := Run([]string{"branch", merge, freshBranch}, "/nonexistent/actions-qa-ci.yml", f, &o, &e); code != 0 || o.String() != "new -> "+freshBranch+"\n" || e.String() != "" {
		t.Fatalf("code %d out %q err %q", code, o.String(), e.String())
	}
	f = &Fake{Heads: map[string]string{freshBranch: older}}
	o.Reset()
	if code := Run([]string{"branch", merge, freshBranch}, "unused", f, &o, &e); code != 1 || o.String() != "" || !strings.Contains(e.String(), older) {
		t.Fatalf("code %d out %q err %q", code, o.String(), e.String())
	}
}
