package main

import (
	"bytes"
	"strings"
	"testing"
)

// The detector over this repository's own commands, built and run.
func TestEveryCommandOfTheRepositoryAnswersAskingForHelp(t *testing.T) {
	var out bytes.Buffer
	if code := run(t.Context(), "../../..", &out); code != 0 {
		t.Errorf("exit %d:\n%s", code, out.String())
	}
}

func TestATreeWithNoCommandsFails(t *testing.T) {
	var out bytes.Buffer
	if code := run(t.Context(), t.TempDir(), &out); code != 1 || !strings.Contains(out.String(), "help detector:") {
		t.Errorf("exit %d: %q", code, out.String())
	}
}
