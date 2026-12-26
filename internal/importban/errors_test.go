package importban

import (
	"strings"
	"testing"
)

// A check that could not run is an error that says why, never an empty result: no pattern to list,
// a directory that is no module, a go.mod that names no module, a listing the toolchain refuses,
// and a toolchain that cannot be found.
func TestACheckThatCannotRunIsAnErrorThatSaysWhy(t *testing.T) {
	cases := []struct {
		name     string
		files    map[string]string
		patterns []string
		path     string
		want     string
	}{
		{"no pattern", map[string]string{"go.mod": "module example.test/m\n"}, nil, "", "no package pattern"},
		{"no go.mod", map[string]string{"a/a.go": "package a\n"}, []string{"./..."}, "", "has no go.mod"},
		{"no module line", map[string]string{"go.mod": "go 1.22\n"}, []string{"./..."}, "", "names no module"},
		{"a listing the toolchain refuses", map[string]string{"go.mod": "module example.test/m\n\nbogus directive\n", "a/a.go": "package a\n"}, []string{"./..."}, "", "go list failed"},
		{"a toolchain that is not there", map[string]string{"go.mod": "module example.test/m\n\ngo 1.22\n", "a/a.go": "package a\n"}, []string{"./..."}, "/nonexistent", "go tool dist list failed"},
	}
	for _, c := range cases {
		dir := writeTree(t, c.files)
		if c.path != "" {
			t.Setenv("PATH", c.path)
		}
		got, err := Offending(t.Context(), dir, c.patterns, mailLibraries)
		if err == nil || !strings.Contains(err.Error(), c.want) || got != nil {
			t.Errorf("%s: got %v, %v, want an error naming %q and no result", c.name, got, err, c.want)
		}
	}
}

// The .git directory is not read: an import in a file under it is no finding.
func TestTheGitDirectoryIsNotRead(t *testing.T) {
	dir := writeModule(t, map[string]string{
		"a/a.go":      "package a\n",
		".git/x/x.go": "package x\n\nimport _ \"net/smtp\"\n",
	})
	if got := offending(t, dir, []string{"./a"}, mailLibraries); len(got) != 0 {
		t.Fatalf("found %v under .git", got)
	}
}
