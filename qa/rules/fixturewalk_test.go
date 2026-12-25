package rules

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// The walk loads every package of a module with its test files, type checks them, and returns the
// folded copy of each test file by its path relative to the module's root.

// inRaw reports whether the file was recorded as not fully type checked.
func inRaw(raw map[string]rawFile, name string) bool {
	_, partial := raw[name]
	return partial
}

func writeModule(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	files["go.mod"] = "module example.test/m\n\ngo 1.22\n"
	for name, body := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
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

// A value that is flagged is reported wherever its file is: in a nested module, behind a build
// constraint, in a testdata directory (as written there). One finding per file, and the reason a
// file was scanned as written rides on its finding.
func TestFixtureTreeReportsAFlaggedValueInEveryKindOfFile(t *testing.T) {
	assembled := "package a\n\nvar awsAccessKeyID = \"AK\" + \"IA\" + \"QRSTUVWX\" + \"YZ234567\"\n"
	whole := "package p\n\nvar awsAccessKeyID = \"" + provider("AK", "IA", "QRSTUVWX", "YZ234567") + "\"\n"
	root := writeModule(t, map[string]string{
		"a/a_test.go":                "package a\n",
		"a/tagged_test.go":           "//go:build neverset\n\n" + assembled,
		"nested/go.mod":              "module example.test/nested\n\ngo 1.22\n",
		"nested/n_test.go":           strings.Replace(assembled, "package a", "package n", 1),
		"a/testdata/src/p/p_test.go": strings.Replace(assembled, "package a", "package p", 1),
		"a/testdata/src/q/q_test.go": whole,
		// A value assembled from named constants: one declared in another file of the directory, one
		// in the file itself. The directory is not a loadable package (an import that resolves to
		// nothing), and the value is still found.
		// A tagged file whose constraint negates a tag, holding a value from named constants; a file
		// that only its name keeps out of the host's load; a file with only an old // +build line.
		"a/neg_test.go":              "//go:build neverset && !other\n\npackage a\n\nconst negHead = \"AK\" + \"IA\"\n\nvar negKey = negHead + \"QRSTUVWX\" + \"YZ234567\"\n",
		"a/x_windows_test.go":        "package a\n\nconst winHead = \"AK\" + \"IA\"\n\nvar winKey = winHead + \"QRSTUVWX\" + \"YZ234567\"\n",
		"a/old_test.go":              "// +build neverset\n\npackage a\n\nconst oldHead = \"AK\" + \"IA\"\n\nvar oldKey = oldHead + \"QRSTUVWX\" + \"YZ234567\"\n",
		"a/testdata/src/r/consts.go": "package r\n\nconst head = \"AK\" + \"IA\"\n",
		"a/testdata/src/r/r_test.go": "package r\n\nimport \"example.test/nowhere\"\n\nconst tail = \"QRSTUVWX\" + \"YZ234567\"\n\nvar awsAccessKeyID = head + tail\n\nvar _ = nowhere.X\n",
	})
	sources, raw, err := collectFixtureSources(root)
	if err != nil {
		t.Fatal(err)
	}
	msgs, err := checkFixtureTree(realGitleaks(t), loadList(t), sources, raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(msgs) != 8 {
		t.Fatalf("want one finding in each of the eight files, got %d: %v", len(msgs), msgs)
	}
	for _, file := range []string{"a/neg_test.go:", "a/x_windows_test.go:", "a/old_test.go:", "a/tagged_test.go:", "nested/n_test.go:", "a/testdata/src/p/p_test.go:", "a/testdata/src/q/q_test.go:", "a/testdata/src/r/r_test.go:"} {
		found := false
		for _, m := range msgs {
			found = found || strings.HasPrefix(m, file)
		}
		if !found {
			t.Fatalf("no finding for %s in %v", file, msgs)
		}
	}
	for _, m := range msgs {
		if strings.HasPrefix(m, "a/testdata/src/r/") && !strings.Contains(m, "[not fully type checked: ") {
			t.Fatalf("a file whose type check had errors must say so: %q", m)
		}
		if !strings.HasPrefix(m, "a/testdata/src/r/") && strings.Contains(m, "[not fully type checked: ") {
			t.Fatalf("a file that type checked carries no such note: %q", m)
		}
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
	// A file behind a build constraint is loaded again with the constraint's tags, so it is
	// folded like any other: only what no load reaches is left as written.
	if !strings.Contains(string(got["a/tagged_test.go"]), `"TU"`) || inRaw(raw, "a/tagged_test.go") {
		t.Fatalf("a tagged file must be loaded with its tag and folded: %q (raw: %v)", got["a/tagged_test.go"], raw)
	}
	src, ok := got["a/testdata/src/p/p_test.go"]
	if !ok {
		t.Fatal("a testdata file was not returned: a file not reached must not be skipped")
	}
	if !strings.Contains(string(src), `"PQ"`) {
		t.Fatalf("a testdata file's literals are joined without types: %q", src)
	}
	if inRaw(raw, "a/testdata/src/p/p_test.go") {
		t.Fatalf("a testdata file that type checks without errors is not a raw file: %v", raw)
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
	sort.Strings(out)
	return out
}

// A variant is loaded by the directories of its files, not as the whole module: a package with
// nothing buildable for the platform must not take the file's own package down with it.
func TestAVariantLoadsOnlyThePackagesOfItsFiles(t *testing.T) {
	root := writeModule(t, map[string]string{
		"u/u.go":              "//go:build linux\n\npackage u\n\nconst Only = \"x\"\n",
		"p/p.go":              "package p\n",
		"p/x_windows_test.go": "package p\n\nconst winHead = \"AK\" + \"IA\"\n\nvar winKey = winHead + \"QRSTUVWX\"\n",
	})
	sources, raw, err := collectFixtureSources(root)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(sources["p/x_windows_test.go"]), "winHead +") || !strings.Contains(string(sources["p/x_windows_test.go"]), `var winKey = "AKIAQRSTUVWX"`) {
		t.Fatalf("the platform file was not folded: %q", sources["p/x_windows_test.go"])
	}
	if inRaw(raw, "p/x_windows_test.go") {
		t.Fatalf("the platform file must be type checked, not leniently: %v", raw)
	}
}
