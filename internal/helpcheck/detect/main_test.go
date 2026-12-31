package main

import (
	"bytes"
	"os"
	"path/filepath"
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

// A command that does not answer --help fails the stage.
func TestACommandWithoutHelpFails(t *testing.T) {
	root := t.TempDir()
	for name, content := range map[string]string{
		"go.mod":               "module example.test/tree\n\ngo 1.26\n",
		"cmd/teamchat/main.go": "package main\n\nimport \"os\"\n\nfunc main() { os.Exit(2) }\n",
	} {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var out bytes.Buffer
	if code := run(t.Context(), root, &out); code != 1 || !strings.Contains(out.String(), "teamchat --help: exit 2") {
		t.Errorf("exit %d: %q", code, out.String())
	}
}
