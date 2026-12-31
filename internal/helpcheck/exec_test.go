package helpcheck

import (
	"os"
	"path/filepath"
	"testing"
)

func TestExecReportsTheExitAndBothStreams(t *testing.T) {
	got, err := Exec(t.TempDir())(t.Context(), "/bin/sh", "-c", "echo out; echo err >&2; exit 3")
	if err != nil {
		t.Fatal(err)
	}
	if got != (Result{Code: 3, Stdout: "out\n", Stderr: "err\n"}) {
		t.Errorf("result %+v", got)
	}
	if _, err := Exec(t.TempDir())(t.Context(), "/no/such/binary"); err == nil {
		t.Error("a binary that did not start gave a result")
	}
}

func TestBuildBuildsACommandOfTheTree(t *testing.T) {
	root := t.TempDir()
	for name, content := range map[string]string{
		"go.mod":           "module example.test/tree\n\ngo 1.26\n",
		"cmd/tool/main.go": "package main\n\nfunc main() {}\n",
	} {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	build := Build(root, t.TempDir())
	bin, err := build(t.Context(), "tool")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(bin); err != nil {
		t.Error(err)
	}
	if _, err := build(t.Context(), "absent"); err == nil {
		t.Error("an absent command built")
	}
}
