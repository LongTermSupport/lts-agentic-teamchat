package rules

import (
	"os/exec"
	"strings"
	"testing"
)

// These cases run the real scanner, the gitleaks release the gate puts first on PATH. A missing
// binary fails the test, never skips it: a check that could not reach a verdict is a failure.

func realGitleaks(t *testing.T) execGitleaks {
	t.Helper()
	path, err := exec.LookPath("gitleaks")
	if err != nil {
		t.Fatalf("the secret scanner is not on PATH, so the fixture check has no verdict: %v", err)
	}
	return execGitleaks{path: path}
}

// A value is built at run time from a function's result, so the repository's own check, which
// folds constants, does not read it whole; the copy the scanner reads has it written out.
func provider(parts ...string) string { return strings.Join(parts, "") }

// Case 1: a value of a listed shape passes the real scan after a key name. The list says its rows
// trip no rule, so this pins that claim and passed the first time it ran; it was not red.
func TestRealScannerPassesAListedValueAfterAKeyName(t *testing.T) {
	list := loadList(t)
	row := list.Rows()[0]
	sources := map[string][]byte{"a_test.go": []byte("package a\n\nvar token = \"" + row.Example + "\"\n")}
	msgs, err := checkFixtureSources(realGitleaks(t), list, sources)
	if err != nil || len(msgs) != 0 {
		t.Fatalf("a listed value must pass the real scan: %v %v", msgs, err)
	}
}

// Case 2: an unlisted provider-shaped value after a key name fails, at its line, naming the rule.
func TestRealScannerFlagsAnUnlistedProviderValue(t *testing.T) {
	value := provider("AK", "IA", "QRSTUVWX", "YZ234567")
	sources := map[string][]byte{"a_test.go": []byte("package a\n\nvar awsAccessKeyID = \"" + value + "\"\n")}
	msgs, err := checkFixtureSources(realGitleaks(t), loadList(t), sources)
	if err != nil {
		t.Fatalf("the scan must run: %v", err)
	}
	if len(msgs) != 1 || !strings.HasPrefix(msgs[0], "a_test.go:3:") {
		t.Fatalf("want one finding at a_test.go:3, got %v", msgs)
	}
	if strings.Contains(msgs[0], value) {
		t.Fatal("a message must name the rule and the position, never the value")
	}
}
