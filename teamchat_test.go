package teamchat

import (
	"bufio"
	"os"
	"strings"
	"testing"
)

// TestModulePathMatchesGoMod holds the path the package reports to the module directive of
// go.mod, so a module renamed in one place and not the other fails here.
func TestModulePathMatchesGoMod(t *testing.T) {
	file, err := os.Open("go.mod")
	if err != nil {
		t.Fatalf("open go.mod: %v", err)
	}
	t.Cleanup(func() {
		if cerr := file.Close(); cerr != nil {
			t.Errorf("close go.mod: %v", cerr)
		}
	})

	declared := ""
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		if rest, ok := strings.CutPrefix(scanner.Text(), "module "); ok {
			declared = strings.TrimSpace(rest)
			break
		}
	}
	if err := scanner.Err(); err != nil {
		t.Fatalf("read go.mod: %v", err)
	}
	if declared == "" {
		t.Fatal("go.mod has no module directive")
	}
	if got := ModulePath(); got != declared {
		t.Errorf("ModulePath() = %q, go.mod declares %q", got, declared)
	}
}

// TestModulePathIsTheGitHubRepository holds the module path to the repository it is fetched from.
func TestModulePathIsTheGitHubRepository(t *testing.T) {
	const want = "github.com/LongTermSupport/lts-agentic-teamchat"
	if got := ModulePath(); got != want {
		t.Errorf("ModulePath() = %q, want %q", got, want)
	}
}
