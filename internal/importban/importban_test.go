package importban

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/pkgexists"
)

// mailLibraries are the paths no code of this module may reach: the standard library's mail clients
// and the common IMAP and SMTP libraries by name. The list is a known limit: a client nobody listed
// passes by name, and the path-element rule (imap, smtp, pop3, jmap in the path of a package this
// module does not own) is the cheap widening that catches most of them. The bus never speaks a mail
// protocol; the adapter does, in its own repository (Plan 00024).
var mailLibraries = []string{
	"net/smtp",
	"net/mail",
	"github.com/emersion/go-imap",
	"github.com/emersion/go-smtp",
	"github.com/mxk/go-imap",
	"github.com/BrianLeishman/go-imap",
}

// writeTree writes files under a fresh directory and returns it; a name is a slash path.
func writeTree(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, body := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// writeModule is a one-module tree, the module being example.test/m.
func writeModule(t *testing.T, files map[string]string) string {
	t.Helper()
	files["go.mod"] = "module example.test/m\n\ngo 1.22\n"
	return writeTree(t, files)
}

func offending(t *testing.T, dir string, patterns, banned []string) []string {
	t.Helper()
	got, err := Offending(t.Context(), dir, patterns, banned)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestADirectImportIsFound(t *testing.T) {
	dir := writeModule(t, map[string]string{"a/a.go": "package a\n\nimport _ \"net/smtp\"\n"})
	got := offending(t, dir, []string{"./..."}, mailLibraries)
	if want := []string{"a/a.go imports net/smtp"}; !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

// The planted transitive import: a reaches net/mail only through b, and the finding names the file
// that imports it.
func TestATransitiveImportIsFoundAndNamesItsFile(t *testing.T) {
	dir := writeModule(t, map[string]string{
		"a/a.go": "package a\n\nimport _ \"example.test/m/b\"\n",
		"b/b.go": "package b\n\nimport _ \"net/mail\"\n",
	})
	got := offending(t, dir, []string{"./a"}, mailLibraries)
	if want := []string{"b/b.go imports net/mail"}; !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

// A test file's import counts: the ban is on what the module can reach, tests included.
func TestATestFilesImportIsFound(t *testing.T) {
	dir := writeModule(t, map[string]string{
		"a/a.go":      "package a\n",
		"a/a_test.go": "package a\n\nimport _ \"net/smtp\"\n",
	})
	got := offending(t, dir, []string{"./a"}, mailLibraries)
	if want := []string{"a/a_test.go imports net/smtp"}; !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

// The class is what the module contains, not what this host's build selects: a file under a build
// constraint for another system, and one no build selects at all, are read all the same.
func TestAFileTheHostBuildLeavesOutIsStillFound(t *testing.T) {
	dir := writeModule(t, map[string]string{
		"a/a.go":         "package a\n",
		"a/a_windows.go": "package a\n\nimport _ \"net/smtp\"\n",
		"a/a_plan9.go":   "package a\n\nimport _ \"net/smtp\"\n",
		"b/b.go":         "//go:build ignore\n\npackage b\n\nimport _ \"net/mail\"\n",
		"c/c.go":         "//go:build neverset\n\npackage c\n\nimport _ \"net/mail\"\n",
	})
	got := offending(t, dir, []string{"./..."}, mailLibraries)
	want := []string{"a/a_plan9.go imports net/smtp", "a/a_windows.go imports net/smtp", "b/b.go imports net/mail", "c/c.go imports net/mail"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

// A dependency outside the module that imports a mail client only for another system is found: the
// listing is made for each system the module is built for, not for the host's alone.
func TestADependencyThatImportsOnAnotherSystemIsFound(t *testing.T) {
	root := writeTree(t, map[string]string{
		"m/go.mod":          "module example.test/m\n\ngo 1.22\n\nrequire example.test/dep v0.0.0\n\nreplace example.test/dep => ../dep\n",
		"m/a/a.go":          "package a\n\nimport _ \"example.test/dep\"\n",
		"dep/go.mod":        "module example.test/dep\n\ngo 1.22\n",
		"dep/dep.go":        "package dep\n",
		"dep/dep_darwin.go": "package dep\n\nimport _ \"net/mail\"\n",
	})
	got := offending(t, filepath.Join(root, "m"), []string{"./..."}, mailLibraries)
	if want := []string{"example.test/dep imports net/mail"}; !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

// The systems are every one the toolchain can build for, not a list of ours: a dependency whose
// only mail import is in a file for freebsd, or for a system no one named, is found too.
func TestADependencyThatImportsOnAnyOtherSystemIsFound(t *testing.T) {
	for _, system := range []string{"freebsd", "plan9", "solaris"} {
		root := writeTree(t, map[string]string{
			"m/go.mod":                  "module example.test/m\n\ngo 1.22\n\nrequire example.test/dep v0.0.0\n\nreplace example.test/dep => ../dep\n",
			"m/a/a.go":                  "package a\n\nimport _ \"example.test/dep\"\n",
			"dep/go.mod":                "module example.test/dep\n\ngo 1.22\n",
			"dep/dep.go":                "package dep\n",
			"dep/dep_" + system + ".go": "package dep\n\nimport _ \"net/smtp\"\n",
		})
		got := offending(t, filepath.Join(root, "m"), []string{"./..."}, mailLibraries)
		if want := []string{"example.test/dep imports net/smtp"}; !slices.Equal(got, want) {
			t.Errorf("%s: got %v, want %v", system, got, want)
		}
	}
}

// The systems come from the toolchain's own list, each operating system once.
func TestTheSystemsAreTheToolchainsOwnOperatingSystems(t *testing.T) {
	all, err := targets(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, target := range all {
		if target.goarch == "" {
			t.Errorf("%s has no architecture", target.goos)
		}
		got = append(got, target.goos)
	}
	for _, want := range []string{"linux", "darwin", "windows", "freebsd", "plan9"} {
		if !slices.Contains(got, want) {
			t.Errorf("%s is missing from %v", want, got)
		}
	}
	if len(slices.Compact(slices.Sorted(slices.Values(got)))) != len(got) {
		t.Errorf("an operating system is listed twice: %v", got)
	}
}

// A prefix bans its subpackages and not a neighbour that only shares its leading letters.
func TestAPrefixBansItsSubpackagesAndNotItsNeighbours(t *testing.T) {
	dir := writeModule(t, map[string]string{
		"a/a.go":        "package a\n\nimport _ \"example.test/m/mail/sub\"\nimport _ \"example.test/m/mailbox\"\n",
		"mail/sub/s.go": "package sub\n",
		"mailbox/m.go":  "package mailbox\n",
	})
	got := offending(t, dir, []string{"./a"}, []string{"example.test/m/mail"})
	if want := []string{"a/a.go imports example.test/m/mail/sub"}; !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

// The widening for a client nobody listed: a path element that is a mail protocol, in the path of a
// package this module does not own, is banned; the module's own package of that name is not.
func TestAPathElementBansAnUnlistedClientAndNotTheModulesOwn(t *testing.T) {
	root := writeTree(t, map[string]string{
		"m/go.mod":        "module example.test/m\n\ngo 1.22\n\nrequire example.test/other v0.0.0\n\nreplace example.test/other => ../other\n",
		"m/a/a.go":        "package a\n\nimport _ \"example.test/other/imap\"\n",
		"m/b/b.go":        "package b\n\nimport _ \"example.test/m/smtp\"\n",
		"m/smtp/s.go":     "package smtp\n",
		"other/go.mod":    "module example.test/other\n\ngo 1.22\n",
		"other/imap/i.go": "package imap\n",
	})
	got := offending(t, filepath.Join(root, "m"), []string{"./..."}, nil)
	if want := []string{"a/a.go imports example.test/other/imap"}; !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestACleanModuleHasNoFinding(t *testing.T) {
	dir := writeModule(t, map[string]string{"a/a.go": "package a\n\nimport _ \"net/http\"\n"})
	if got := offending(t, dir, []string{"./..."}, mailLibraries); len(got) != 0 {
		t.Fatalf("got %v", got)
	}
}

// A listing that could not run is an error, never an empty result: no verdict is a failure.
func TestAListingThatFailsIsAnError(t *testing.T) {
	dir := writeModule(t, map[string]string{"a/a.go": "package a\n\nimport _ \"example.test/m/missing\"\n"})
	if _, err := Offending(t.Context(), dir, []string{"./..."}, mailLibraries); err == nil {
		t.Fatal("a package that does not load must be an error")
	}
}

// A file that does not parse is an error too: it has no verdict.
func TestAFileThatDoesNotParseIsAnError(t *testing.T) {
	dir := writeModule(t, map[string]string{"a/a.go": "package a\n\nimport (\n"})
	if _, err := Offending(t.Context(), dir, []string{"./..."}, mailLibraries); err == nil {
		t.Fatal("a file that does not parse must be an error")
	}
}

// The standard-library names are proven to be packages before they are relied on; the third-party
// paths are modules this one does not require, so they are held by the whole-module test below.
func TestTheStandardLibraryBansNamePackages(t *testing.T) {
	pkgexists.Named(t, "net/smtp", "net/mail")
}

// The class itself: nothing of this module, its tests or its dependencies, on any system it builds
// for, reaches a mail library.
func TestTheModuleReachesNoMailLibrary(t *testing.T) {
	for _, f := range offending(t, filepath.Join("..", ".."), []string{"./..."}, mailLibraries) {
		t.Error(f)
	}
}

// packageOf drops the mark a test variant carries in a listing.
func TestPackageOfDropsTheTestVariantMark(t *testing.T) {
	for in, want := range map[string]string{"p": "p", "p [p.test]": "p", "p.test": "p.test"} {
		if got := packageOf(in); got != want {
			t.Errorf("packageOf(%q) = %q, want %q", in, got, want)
		}
	}
}
