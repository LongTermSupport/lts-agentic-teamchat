package importban

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/pkgexists"
)

// mailLibraries are the packages no code of this module may reach: the standard library's mail
// clients and the common IMAP and SMTP libraries. The bus never speaks a mail protocol; the adapter
// does, in its own repository (Plan 00024).
var mailLibraries = []string{
	"net/smtp",
	"net/mail",
	"github.com/emersion/go-imap",
	"github.com/emersion/go-smtp",
	"github.com/mxk/go-imap",
	"github.com/BrianLeishman/go-imap",
}

func writeModule(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	files["go.mod"] = "module example.test/m\n\ngo 1.22\n"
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

func TestADirectImportIsFound(t *testing.T) {
	dir := writeModule(t, map[string]string{"a/a.go": "package a\n\nimport _ \"net/smtp\"\n"})
	got, err := Offending(t.Context(), dir, []string{"./..."}, mailLibraries)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"example.test/m/a imports net/smtp"}; !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

// The planted transitive import: a reaches net/mail only through b, and the finding names the
// package that imports it.
func TestATransitiveImportIsFoundAndNamesItsImporter(t *testing.T) {
	dir := writeModule(t, map[string]string{
		"a/a.go": "package a\n\nimport _ \"example.test/m/b\"\n",
		"b/b.go": "package b\n\nimport _ \"net/mail\"\n",
	})
	got, err := Offending(t.Context(), dir, []string{"./a"}, mailLibraries)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"example.test/m/b imports net/mail"}; !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

// A test file's import counts: the ban is on what the module can reach, tests included.
func TestATestFilesImportIsFound(t *testing.T) {
	dir := writeModule(t, map[string]string{
		"a/a.go":      "package a\n",
		"a/a_test.go": "package a\n\nimport _ \"net/smtp\"\n",
	})
	got, err := Offending(t.Context(), dir, []string{"./a"}, mailLibraries)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || !strings.HasSuffix(got[0], " imports net/smtp") {
		t.Fatalf("a test file's import must be found, got %v", got)
	}
}

// A package under a banned prefix is banned too, and a package that only shares the leading letters
// of one is not.
func TestAPrefixBansItsSubpackagesAndNotItsNeighbours(t *testing.T) {
	dir := writeModule(t, map[string]string{
		"a/a.go":        "package a\n\nimport _ \"example.test/m/mail/sub\"\nimport _ \"example.test/m/mailbox\"\n",
		"mail/sub/s.go": "package sub\n",
		"mailbox/m.go":  "package mailbox\n",
	})
	got, err := Offending(t.Context(), dir, []string{"./a"}, []string{"example.test/m/mail"})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"example.test/m/a imports example.test/m/mail/sub"}; !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestACleanModuleHasNoFinding(t *testing.T) {
	dir := writeModule(t, map[string]string{"a/a.go": "package a\n\nimport _ \"net/http\"\n"})
	got, err := Offending(t.Context(), dir, []string{"./..."}, mailLibraries)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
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

// The standard-library names are proven to be packages before they are relied on; the third-party
// prefixes are modules this one does not require, so only their absence from the build is checked,
// by the whole-module test below.
func TestTheStandardLibraryBansNamePackages(t *testing.T) {
	pkgexists.Named(t, "net/smtp", "net/mail")
}

// The class itself: nothing of this module, its tests or its dependencies reaches a mail library.
func TestTheModuleReachesNoMailLibrary(t *testing.T) {
	got, err := Offending(t.Context(), filepath.Join("..", ".."), []string{"./..."}, mailLibraries)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range got {
		t.Error(f)
	}
}
