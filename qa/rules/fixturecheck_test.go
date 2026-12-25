package rules

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The fixture check over this repository: every constant string of every test file is handed to the
// real secret scan whole, with the configuration generated from the pinned list. A finding fails the
// test at the file and line it was written on. The scanner binary is the one the gate pins, and its
// version is checked against the lock of the QA module this repository pins.

const qaModule = "github.com/LongTermSupport/go-qa-ci"

// pinnedToolsLock reads the tools.lock of the pinned QA module, the one source of the scanner's
// version. A module directory or lock that cannot be read is an error.
func pinnedToolsLock(t *testing.T) string {
	t.Helper()
	out, err := exec.Command("go", "list", "-m", "-f", "{{.Dir}}", qaModule).Output()
	if err != nil {
		t.Fatalf("the directory of %s could not be found: %v", qaModule, err)
	}
	lock, err := os.ReadFile(filepath.Join(strings.TrimSpace(string(out)), "tools.lock"))
	if err != nil {
		t.Fatalf("the tools.lock of %s could not be read: %v", qaModule, err)
	}
	return string(lock)
}

func TestFixturesHoldNoValueTheSecretScanFlags(t *testing.T) {
	scanner := realGitleaks(t)
	sources, raw, err := collectFixtureSources(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	msgs, err := checkFixtureSources(scanner, loadList(t), sources)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range msgs {
		if file, _, ok := strings.Cut(m, ":"); ok && raw[file] != "" {
			m += " [scanned as written: " + raw[file] + "]"
		}
		t.Error(m)
	}
}
