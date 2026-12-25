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
	out, err := exec.CommandContext(t.Context(), "go", "list", "-m", "-f", "{{.Dir}}", qaModule).Output()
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
	msgs, err := checkFixtureTree(scanner, loadList(t), sources, raw)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%d test files; %s", len(sources), rawSummary(raw))
	for _, m := range msgs {
		t.Error(m)
	}
	if len(msgs) > 0 {
		t.Error(fixtureCheckLimit)
	}
}

// fixtureCheckLimit is the known limit of the check, said wherever it fails: a pinned case holds it.
const fixtureCheckLimit = "known limit of this check: only constants are judged; a value built by a call (Join, Sprintf, a byte slice, a reversal) is not"

// The known limit, pinned: a provider-shaped value assembled by a call is not flagged, because the
// fold judges constants and a call is not one. This case is green on purpose today and turns red the
// day the check learns to judge calls, so the widening is a decision and not an accident (Plan 00031
// names the limit).
func TestFixtureCheckDoesNotJudgeAValueBuiltByACall(t *testing.T) {
	src := "package a\n\nimport \"strings\"\n\nvar built = strings.Join([]string{\"AK\", \"IA\", \"QRSTUVWX\", \"YZ234567\"}, \"\")\n"
	fset, file, info := checked(t, src)
	folded, err := foldConstantStrings(fset, file, info, []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	msgs, err := checkFixtureSources(realGitleaks(t), loadList(t), map[string][]byte{"a_test.go": folded})
	if err != nil {
		t.Fatalf("the scan must run: %v", err)
	}
	if len(msgs) != 0 {
		t.Fatalf("the known limit has moved: a value built by a call is now flagged, %v; update the plan and the limit text", msgs)
	}
}
