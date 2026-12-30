package land

import (
	"errors"
	"strings"
	"testing"
)

const (
	merge  = "c6a217a6a6b6ded062661fa344dc31d7c1d153df"
	older  = "9b10e03e80fe51b7467a93126f2c0d8066e17111"
	branch = "ci/land-x"
)

var required = []string{"go-qa / Scope", "go-qa / go-qa (ubuntu-24.04)", "public-safety / Denylist scan"}

func green(contexts ...string) []CheckRun {
	runs := make([]CheckRun, 0, len(contexts))
	for _, c := range contexts {
		runs = append(runs, CheckRun{Name: c, Status: "completed", Conclusion: "success"})
	}
	return runs
}

func fakeWith(head string, runs ...CheckRun) *Fake {
	return &Fake{Heads: map[string]string{branch: head}, Runs: map[string][]CheckRun{merge: runs}}
}

func refusal(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil {
		t.Fatalf("want a refusal naming %q, got none", want)
	}
	if !strings.Contains(err.Error(), want) {
		t.Fatalf("refusal %q does not name %q", err.Error(), want)
	}
}

func TestEveryRequiredCheckGreenOnTheMergeIsAccepted(t *testing.T) {
	f := fakeWith(merge, green(required...)...)
	if err := Check(f, required, merge, branch); err != nil {
		t.Fatalf("a fully green merge was refused: %v", err)
	}
}

func TestAReusedBranchNameIsRefused(t *testing.T) {
	f := fakeWith(older, green(required...)...)
	refusal(t, Check(f, required, merge, branch), "branch "+branch+" is at "+older)
}

func TestABranchThatIsNotOnTheRemoteIsRefused(t *testing.T) {
	f := &Fake{Heads: map[string]string{}, Runs: map[string][]CheckRun{merge: green(required...)}}
	refusal(t, Check(f, required, merge, branch), "branch "+branch+" is not on the remote")
}

func TestRunsOfAnotherShaAreNotTheMerges(t *testing.T) {
	f := &Fake{Heads: map[string]string{branch: merge}, Runs: map[string][]CheckRun{older: green(required...)}}
	refusal(t, Check(f, required, merge, branch), "no check runs for "+merge)
}

func TestARunNotYetFinishedIsRefused(t *testing.T) {
	runs := green(required[:2]...)
	runs = append(runs, CheckRun{Name: required[2], Status: "in_progress"})
	refusal(t, Check(fakeWith(merge, runs...), required, merge, branch), required[2]+" is in_progress")
}

func TestARequiredCheckMissingFromTheRunsIsRefused(t *testing.T) {
	refusal(t, Check(fakeWith(merge, green(required[:2]...)...), required, merge, branch), required[2]+" has no run")
}

func TestAPublicSafetyCheckMissingIsRefused(t *testing.T) {
	err := Check(fakeWith(merge, green("go-qa / Scope", "go-qa / go-qa (ubuntu-24.04)")...), required, merge, branch)
	refusal(t, err, "public-safety / Denylist scan has no run")
}

func TestAFailedRequiredCheckIsRefused(t *testing.T) {
	runs := green(required[:2]...)
	runs = append(runs, CheckRun{Name: required[2], Status: "completed", Conclusion: "failure"})
	refusal(t, Check(fakeWith(merge, runs...), required, merge, branch), required[2]+" concluded failure")
}

func TestASkippedRequiredCheckIsNotASuccess(t *testing.T) {
	runs := green(required[:2]...)
	runs = append(runs, CheckRun{Name: required[2], Status: "completed", Conclusion: "skipped"})
	refusal(t, Check(fakeWith(merge, runs...), required, merge, branch), required[2]+" concluded skipped")
}

func TestEveryRefusalIsNamedNotJustTheFirst(t *testing.T) {
	runs := []CheckRun{{Name: required[0], Status: "completed", Conclusion: "failure"}}
	err := Check(fakeWith(merge, runs...), required, merge, branch)
	refusal(t, err, required[0]+" concluded failure")
	refusal(t, err, required[1]+" has no run")
	refusal(t, err, required[2]+" has no run")
}

func TestNoRequiredChecksIsARefusal(t *testing.T) {
	refusal(t, Check(fakeWith(merge, green(required...)...), nil, merge, branch), "no required checks")
}

func TestAnEmptyShaOrBranchIsRefused(t *testing.T) {
	f := fakeWith(merge, green(required...)...)
	refusal(t, Check(f, required, "", branch), "no sha")
	refusal(t, Check(f, required, merge, ""), "no branch")
}

func TestAForgeErrorIsAFailureNotAPass(t *testing.T) {
	f := fakeWith(merge, green(required...)...)
	f.HeadsErr = errors.New("remote unreachable")
	refusal(t, Check(f, required, merge, branch), "remote unreachable")

	f = fakeWith(merge, green(required...)...)
	f.RunsErr = errors.New("rate limited")
	refusal(t, Check(f, required, merge, branch), "rate limited")
}

func TestPushMovesMainOnlyAfterTheChecksPass(t *testing.T) {
	f := fakeWith(merge, green(required...)...)
	if _, err := Push(f, required, merge, branch); err != nil {
		t.Fatalf("push of a green merge: %v", err)
	}
	if len(f.Pushed) != 1 || f.Pushed[0] != merge {
		t.Fatalf("pushed %v, want exactly %s", f.Pushed, merge)
	}
}

func TestPushRefusesWithoutAGreenMerge(t *testing.T) {
	f := fakeWith(merge, green(required[:2]...)...)
	refusal(t, pushed(f, merge), required[2]+" has no run")
	if len(f.Pushed) != 0 {
		t.Fatalf("main moved despite the refusal: %v", f.Pushed)
	}
}

func TestPushRefusesRunsOfAnotherSha(t *testing.T) {
	f := &Fake{Runs: map[string][]CheckRun{older: green(required...)}}
	refusal(t, pushed(f, merge), "no check runs for "+merge)
	if len(f.Pushed) != 0 {
		t.Fatalf("main moved on another sha's runs: %v", f.Pushed)
	}
}

func TestARefusedPushIsReported(t *testing.T) {
	f := fakeWith(merge, green(required...)...)
	f.PushErr = errors.New("protected branch rejected the push")
	refusal(t, pushed(f, merge), "protected branch rejected the push")
}

// Two runs may carry one check's name on a sha, from two branches: every one must have
// succeeded, whatever order the forge lists them in.
func TestEveryRunOfARequiredNameMustSucceed(t *testing.T) {
	bad := CheckRun{Name: required[0], Status: "completed", Conclusion: "failure"}
	for _, runs := range [][]CheckRun{
		append([]CheckRun{bad}, green(required...)...),
		append(green(required...), bad),
	} {
		refusal(t, Check(fakeWith(merge, runs...), required, merge, branch), required[0]+" concluded failure")
	}
}

func TestOnlyAFullShaIsJudged(t *testing.T) {
	for _, sha := range []string{"HEAD", "main", "ci/x", merge[:12], merge + "0"} {
		f := fakeWith(sha, green(required...)...)
		refusal(t, Check(f, required, sha, branch), "not a full commit sha")
		_, err := Push(f, required, sha, branch)
		refusal(t, err, "not a full commit sha")
		if len(f.Pushed) != 0 {
			t.Fatalf("pushed %v", f.Pushed)
		}
	}
}

func TestPushRefusesAReusedBranchName(t *testing.T) {
	f := fakeWith(older, green(required...)...)
	f.Runs[merge] = green(required...)
	_, err := Push(f, required, merge, branch)
	refusal(t, err, "the name was reused")
	if len(f.Pushed) != 0 {
		t.Fatalf("pushed %v", f.Pushed)
	}
}

// pushed is Push's error alone.
func pushed(f Forge, sha string) error {
	_, err := Push(f, required, sha, branch)
	return err
}
