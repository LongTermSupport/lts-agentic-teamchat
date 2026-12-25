package rules

import (
	"errors"
	"os/exec"
	"strings"
	"testing"
)

func TestTheRealRunnerReturnsWhatTheToolPrintsForVersion(t *testing.T) {
	goBin, err := exec.LookPath("go")
	if err != nil {
		t.Fatalf("the go tool is needed as a stand-in for a tool that prints a version: %v", err)
	}
	got, err := execGitleaks{path: goBin}.Version()
	if err != nil {
		t.Fatalf("a tool that prints a version must give one: %v", err)
	}
	if !strings.Contains(got, "go1") {
		t.Fatalf("the printed version must come back whole, got %q", got)
	}
}

func TestTheRealRunnerReportsAMissingToolAsNotFound(t *testing.T) {
	_, err := execGitleaks{path: "no-such-scanner-binary"}.Version()
	if !errors.Is(err, exec.ErrNotFound) {
		t.Fatalf("a missing binary must be exec.ErrNotFound so the check names it, got %v", err)
	}
}

func TestTheRealRunnerFailsByNameWhenTheToolExitsNonZero(t *testing.T) {
	falseBin, err := exec.LookPath("false")
	if err != nil {
		t.Fatalf("the false tool is needed as a stand-in for a tool that fails: %v", err)
	}
	_, err = execGitleaks{path: falseBin}.Version()
	if err == nil {
		t.Fatal("a tool that exits non-zero has given no version: that is an error")
	}
	if errors.Is(err, exec.ErrNotFound) {
		t.Fatalf("a failing tool is not a missing tool, got %v", err)
	}
}
