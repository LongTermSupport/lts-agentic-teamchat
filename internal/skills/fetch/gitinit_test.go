package fetch_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/skills/fetch"
)

// Init makes the clone directory a bare repository, and again over one is no error.
func TestGitCLIInitMakesTheCloneAndIsRepeatable(t *testing.T) {
	needTools(t)
	g := fetch.GitCLI{Dir: filepath.Join(t.TempDir(), "nested", "clone")}
	for range 2 {
		if err := g.Init(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(filepath.Join(g.Dir, "HEAD")); err != nil {
		t.Fatalf("no bare repository at %s: %v", g.Dir, err)
	}
}

// A clone directory that cannot be made is an error, not a repository somewhere else.
func TestGitCLIInitRefusesAnUnmakeableDirectory(t *testing.T) {
	needTools(t)
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := (fetch.GitCLI{Dir: filepath.Join(file, "clone")}).Init(t.Context()); err == nil {
		t.Fatal("Init went on under a file")
	}
}
