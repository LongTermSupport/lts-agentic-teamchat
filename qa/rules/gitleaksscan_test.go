package rules

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// These cases run the real scanner, the gitleaks release the gate puts first on PATH. A missing
// binary fails the test, never skips it: a check that could not reach a verdict is a failure.

// realGitleaks is the scanner on PATH, checked against the version the pinned QA module locks. A
// scanner of another version, or one that prints none, fails the test by name: a stub named
// gitleaks does not get a verdict.
func realGitleaks(t *testing.T) execGitleaks {
	t.Helper()
	locked, err := lockedGitleaksVersion(pinnedToolsLock(t))
	if err != nil {
		t.Fatalf("the pinned scanner version is unknown: %v", err)
	}
	g, err := verifiedGitleaks(locked)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

// A scanner whose version was not checked cannot scan: the check is part of getting one.
func TestAScannerNotVerifiedRefusesToScan(t *testing.T) {
	path, err := exec.LookPath("gitleaks")
	if err != nil {
		t.Fatalf("the secret scanner is not on PATH: %v", err)
	}
	if _, err := (execGitleaks{path: path}).Scan(t.TempDir(), nil); err == nil {
		t.Fatal("a scanner built without the version check must refuse to scan")
	}
}

func TestVerifiedGitleaksRefusesAnotherVersion(t *testing.T) {
	if _, err := verifiedGitleaks("0.0.0-not-the-locked-version"); err == nil {
		t.Fatal("a scanner of another version than the lock must not be accepted")
	}
}

// The binary that printed the locked version is the one that scans: a binary of the same name put
// earlier on PATH after the check must not take its place.
func TestVerifiedGitleaksScansTheBinaryItVerified(t *testing.T) {
	locked, err := lockedGitleaksVersion(pinnedToolsLock(t))
	if err != nil {
		t.Fatalf("the pinned scanner version is unknown: %v", err)
	}
	g, err := verifiedGitleaks(locked)
	if err != nil {
		t.Fatal(err)
	}
	// The decoy is a link named like the scanner to a program that always fails: if a scan starts
	// it, the scan fails, so a passing scan is the verified binary's.
	failing, err := exec.LookPath("false")
	if err != nil {
		t.Fatalf("the failing program the decoy links to is not on PATH: %v", err)
	}
	decoyDir := t.TempDir()
	if err := os.Symlink(failing, filepath.Join(decoyDir, "gitleaks")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", decoyDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	if _, err := g.Scan(t.TempDir(), loadList(t).GitleaksConfig()); err != nil {
		t.Fatalf("the scan must run the binary that was verified, wherever PATH now points: %v", err)
	}
}

// An inline allow comment must not hide a finding: the repository has no exemption route.
func TestRealScannerIgnoresAnInlineAllowComment(t *testing.T) {
	value := provider("AK", "IA", "QRSTUVWX", "YZ234567")
	src := "package a\n\nvar awsAccessKeyID = \"" + value + "\" // gitleaks:allow\n"
	msgs, err := checkFixtureSources(realGitleaks(t), loadList(t), map[string][]byte{"a_test.go": []byte(src)})
	if err != nil {
		t.Fatalf("the scan must run: %v", err)
	}
	if len(msgs) != 1 {
		t.Fatalf("a value marked allowed inline must still be flagged, got %v", msgs)
	}
}

// A constant that spans lines folds without moving what follows it: a finding after it is placed on
// the line it was written on.
func TestRealScannerPlacesAFindingAfterAMultiLineConstant(t *testing.T) {
	value := provider("AK", "IA", "QRSTUVWX", "YZ234567")
	src := "package a\n\nconst k = \"abc\" +\n\t\"def\"\n\nvar awsAccessKeyID = \"" + value + "\"\n"
	list := loadList(t)
	fset, file, info := checked(t, src)
	folded, err := foldConstantStrings(fset, file, info, []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	msgs, err := checkFixtureSources(realGitleaks(t), list, map[string][]byte{"a_test.go": folded})
	if err != nil {
		t.Fatal(err)
	}
	if len(msgs) != 1 || !strings.HasPrefix(msgs[0], "a_test.go:6:") {
		t.Fatalf("want one finding at a_test.go:6, got %v", msgs)
	}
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
