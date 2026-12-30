package land

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

func runWith(t *testing.T, f Forge, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	cfg := writeConfig(t, "requiredChecks:\n  - context: "+strings.Join(required, "\n  - context: ")+"\n")
	var o, e bytes.Buffer
	code = Run(args, cfg, f, &o, &e)
	return code, o.String(), e.String()
}

func TestCheckVerbPrintsTheVerdictAndPushesNothing(t *testing.T) {
	f := fakeWith(merge, green(required...)...)
	code, out, errOut := runWith(t, f, "check", merge, branch)
	if code != 0 || !strings.Contains(out, "ok "+merge) || errOut != "" {
		t.Fatalf("code %d out %q err %q", code, out, errOut)
	}
	if len(f.Pushed) != 0 {
		t.Fatalf("check pushed %v", f.Pushed)
	}
}

func TestCheckVerbRefusalGoesToStderrWithAFailingCode(t *testing.T) {
	code, out, errOut := runWith(t, fakeWith(older, green(required...)...), "check", merge, branch)
	if code == 0 || out != "" || !strings.Contains(errOut, "branch "+branch+" is at "+older) {
		t.Fatalf("code %d out %q err %q", code, out, errOut)
	}
}

func TestPushVerbMovesMainOnAGreenMerge(t *testing.T) {
	f := fakeWith(merge, green(required...)...)
	code, out, errOut := runWith(t, f, "push", merge, branch)
	if code != 0 || !strings.Contains(out, "0000000..1111111 -> main") || len(f.Pushed) != 1 || errOut != "" {
		t.Fatalf("code %d out %q err %q pushed %v", code, out, errOut, f.Pushed)
	}
}

func TestPushVerbRefusesAMergeWhoseRunsAreAnotherShas(t *testing.T) {
	f := &Fake{Heads: map[string]string{branch: merge}, Runs: map[string][]CheckRun{older: green(required...)}}
	code, _, errOut := runWith(t, f, "push", merge, branch)
	if code == 0 || !strings.Contains(errOut, "no check runs for "+merge) || len(f.Pushed) != 0 {
		t.Fatalf("code %d err %q pushed %v", code, errOut, f.Pushed)
	}
}

func TestPushVerbReportsAForgeFailure(t *testing.T) {
	f := fakeWith(merge, green(required...)...)
	f.PushErr = errors.New("rejected")
	code, _, errOut := runWith(t, f, "push", merge, branch)
	if code == 0 || !strings.Contains(errOut, "rejected") {
		t.Fatalf("code %d err %q", code, errOut)
	}
}

func TestBadUsageIsRefused(t *testing.T) {
	f := fakeWith(merge, green(required...)...)
	for _, args := range [][]string{nil, {"check"}, {"check", merge}, {"check", merge, branch, "extra"}, {"push"}, {"push", merge}, {"push", merge, branch, "extra"}, {"land", merge}} {
		code, out, errOut := runWith(t, f, args...)
		if code != 2 || out != "" || !strings.Contains(errOut, "usage:") {
			t.Fatalf("args %v: code %d out %q err %q", args, code, out, errOut)
		}
	}
}

func TestAnUnreadableRequiredFileFailsBothVerbs(t *testing.T) {
	var o, e bytes.Buffer
	f := fakeWith(merge, green(required...)...)
	if code := Run([]string{"check", merge, branch}, "/nonexistent/actions-qa-ci.yml", f, &o, &e); code == 0 || !strings.Contains(e.String(), "actions-qa-ci.yml") {
		t.Fatalf("code %d err %q", code, e.String())
	}
	if code := Run([]string{"push", merge, branch}, "/nonexistent/actions-qa-ci.yml", f, &o, &e); code == 0 || len(f.Pushed) != 0 {
		t.Fatalf("code %d pushed %v", code, f.Pushed)
	}
}
