package rules

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The walk loads every package of a module with its test files, type checks them, and returns the
// folded copy of each test file by its path relative to the module's root.

func writeModule(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	files["go.mod"] = "module example.test/m\n\ngo 1.22\n"
	for name, body := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestCollectFixtureSourcesFoldsEachTestFileOnceByRelativeName(t *testing.T) {
	root := writeModule(t, map[string]string{
		"a/a.go":          "package a\n\nconst Head = \"AB\"\n",
		"a/a_test.go":     "package a\n\nvar key = Head + \"CD\"\n",
		"a/ext_test.go":   "package a_test\n\nvar other = \"E\" + \"F\"\n",
		"b/b_test.go":     "package b\n\nvar whole = \"whole\"\n",
		"a/testdata/x.go": "package x\n\nvar skipped = \"S\" + \"T\"\n",
	})
	got, raw, err := collectFixtureSources(root)
	if err != nil {
		t.Fatalf("collect: %v", err)
	}
	if len(raw) != 0 {
		t.Fatalf("every file was reached, none should be raw: %v", raw)
	}
	if len(got) != 3 {
		t.Fatalf("want the three test files and nothing else, got %d: %v", len(got), keys(got))
	}
	if !strings.Contains(string(got["a/a_test.go"]), `"ABCD"`) {
		t.Fatalf("a constant from the package's own file was not folded: %q", got["a/a_test.go"])
	}
	if !strings.Contains(string(got["a/ext_test.go"]), `"EF"`) {
		t.Fatalf("an external test package's file was not folded: %q", got["a/ext_test.go"])
	}
	if string(got["b/b_test.go"]) != "package b\n\nvar whole = \"whole\"\n" {
		t.Fatalf("a file with nothing to fold changed: %q", got["b/b_test.go"])
	}
}

// The check is given the root as a relative path (the repository's root from the package
// directory), and the files the loader names are absolute: both must meet.
func TestCollectFixtureSourcesTakesARelativeRoot(t *testing.T) {
	root := writeModule(t, map[string]string{"a/a_test.go": "package a\n\nvar key = \"AB\" + \"CD\"\n"})
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	rel, err := filepath.Rel(cwd, root)
	if err != nil {
		t.Fatal(err)
	}
	got, _, err := collectFixtureSources(rel)
	if err != nil {
		t.Fatalf("a relative root must work: %v", err)
	}
	if !strings.Contains(string(got["a/a_test.go"]), `"ABCD"`) {
		t.Fatalf("not folded: %q", got["a/a_test.go"])
	}
}

// A module that does not type check has no verdict: the walk fails and names the package.
func TestCollectFixtureSourcesFailsOnAPackageThatDoesNotTypeCheck(t *testing.T) {
	root := writeModule(t, map[string]string{"a/a_test.go": "package a\n\nvar broken int = \"not an int\"\n"})
	if _, _, err := collectFixtureSources(root); err == nil {
		t.Fatal("a package that does not type check must fail the walk")
	}
}

// A test file the loader does not reach is not skipped: it is returned as it is on disk, with the
// reason it was not folded. The files here are in a nested module, behind a build constraint and
// under a testdata directory.
func TestCollectFixtureSourcesReturnsEveryTestFileOnDisk(t *testing.T) {
	root := writeModule(t, map[string]string{
		"a/a_test.go":                 "package a\n\nvar k = \"A\" + \"B\"\n",
		"a/tagged_test.go":            "//go:build neverset\n\npackage a\n\nvar t = \"T\" + \"U\"\n",
		"nested/go.mod":               "module example.test/nested\n\ngo 1.22\n",
		"nested/n_test.go":            "package n\n\nvar k = \"N\" + \"O\"\n",
		"a/testdata/src/p/p_test.go":  "package p\n\nvar k = \"P\" + \"Q\"\n",
		".git/hooks/not_a_test.go":    "package h\n",
		"a/testdata/src/q/other.go":   "package q\n",
		"a/testdata/src/p/broken.txt": "x",
	})
	got, raw, err := collectFixtureSources(root)
	if err != nil {
		t.Fatalf("collect: %v", err)
	}
	if !strings.Contains(string(got["a/a_test.go"]), `"AB"`) {
		t.Fatalf("a reached file must be folded: %q", got["a/a_test.go"])
	}
	for _, name := range []string{"a/tagged_test.go", "a/testdata/src/p/p_test.go"} {
		src, ok := got[name]
		if !ok {
			t.Fatalf("%s was not returned: a file not reached must not be skipped", name)
		}
		if strings.Contains(string(src), `"TU"`) || strings.Contains(string(src), `"PQ"`) {
			t.Fatalf("%s was returned folded, want raw: %q", name, src)
		}
		if raw[name] == "" {
			t.Fatalf("%s has no reason for being scanned raw: %v", name, raw)
		}
	}
	if _, ok := got["nested/n_test.go"]; !ok {
		t.Fatalf("a file of a nested module was not returned: %v", keys(got))
	}
	if strings.Contains(string(got["nested/n_test.go"]), `"N" + "O"`) {
		t.Fatalf("a nested module loads with its own module and is folded: %q", got["nested/n_test.go"])
	}
	for name := range got {
		if strings.HasPrefix(name, ".git/") {
			t.Fatalf("%s is under .git", name)
		}
	}
}

func keys(m map[string][]byte) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
