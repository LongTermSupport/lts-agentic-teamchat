package rules

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

// A file out of the default load is loaded again as the platform and tags that satisfy it: the
// constraint's //go:build line (or its // +build lines), and the GOOS and GOARCH its name carries.

func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

var testPlatforms = platforms{
	oses:   map[string]bool{"linux": true, "windows": true, "darwin": true},
	arches: map[string]bool{"amd64": true, "arm64": true},
}

func TestVariantForPicksAPlatformAndTagsThatSatisfyTheFile(t *testing.T) {
	for name, tc := range map[string]struct {
		file, src string
		want      variant
	}{
		"one tag":              {"a_test.go", "//go:build neverset\n\npackage a\n", variant{tags: "neverset"}},
		"a tag and a negated":  {"a_test.go", "//go:build neverset && !other\n\npackage a\n", variant{tags: "neverset"}},
		"or takes the least":   {"a_test.go", "//go:build b || c\n\npackage a\n", variant{tags: "b"}},
		"a plus build line":    {"a_test.go", "// +build old\n\npackage a\n", variant{tags: "old"}},
		"two plus build lines": {"a_test.go", "// +build one\n// +build two\n\npackage a\n", variant{tags: "one,two"}},
		"an os in the name":    {"a_windows_test.go", "package a\n", variant{goos: "windows"}},
		"os and arch in name":  {"a_linux_arm64_test.go", "package a\n", variant{goos: "linux", goarch: "arm64"}},
		"an arch in the name":  {"a_arm64_test.go", "package a\n", variant{goarch: "arm64"}},
		"an os tag":            {"a_test.go", "//go:build windows && extra\n\npackage a\n", variant{goos: "windows", tags: "extra"}},
		"a negated tag only":   {"a_test.go", "//go:build !neverset\n\npackage a\n", variant{}},
	} {
		t.Run(name, func(t *testing.T) {
			got, ok, err := variantFor(tc.file, []byte(tc.src), testPlatforms)
			if err != nil {
				t.Fatal(err)
			}
			if !ok {
				t.Fatal("a satisfiable file found no variant")
			}
			if got != tc.want {
				t.Fatalf("got %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestVariantForNamesAFileNoSetOfTagsSatisfies(t *testing.T) {
	_, ok, err := variantFor("a_test.go", []byte("//go:build x && !x\n\npackage a\n"), testPlatforms)
	if err != nil {
		t.Fatal(err)
	}
	if ok {
		t.Fatal("a constraint nothing satisfies must not find a variant")
	}
}

func TestVariantForFailsOnAConstraintThatDoesNotParse(t *testing.T) {
	if _, _, err := variantFor("a_test.go", []byte("//go:build a &&\n\npackage a\n"), testPlatforms); err == nil {
		t.Fatal("a constraint that does not parse has no verdict and must fail")
	}
}

func TestToolchainPlatformsListsTheRealOnes(t *testing.T) {
	p, err := toolchainPlatforms()
	if err != nil {
		t.Fatal(err)
	}
	if !p.oses["linux"] || !p.oses["windows"] || !p.arches["amd64"] || !p.arches["arm64"] {
		t.Fatalf("the toolchain's platforms are missing the common ones: %v %v", p.oses, p.arches)
	}
	if p.oses["amd64"] || p.arches["linux"] {
		t.Fatal("an operating system and an architecture were mixed up")
	}
}

// A directory that is not a loadable package is still checked as one, with its imports left
// unresolved, so a value put together from its named constants is folded.
func TestFoldDirectoryResolvesNamedConstantsWithoutTheImports(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"consts.go": "package r\n\nconst head = \"AK\" + \"IA\"\n",
		"r_test.go": "package r\n\nimport \"example.test/nowhere\"\n\nconst tail = \"QR\"\n\nvar k = head + tail\n\nvar _ = nowhere.X\n",
	}
	writeFiles(t, dir, files)
	got, err := foldDirectory(dir, []string{"r_test.go"})
	if err != nil {
		t.Fatal(err)
	}
	if got.typeErr == nil {
		t.Fatal("the unresolved import is an error the caller must hear of")
	}
	if !reflect.DeepEqual(got.unresolved, []string{"example.test/nowhere"}) {
		t.Fatalf("the unresolved import must be named, got %v", got.unresolved)
	}
	if !strings.Contains(string(got.files["r_test.go"]), `var k = "AKIAQR"`) {
		t.Fatalf("the named constants were not folded: %q", got.files["r_test.go"])
	}
}

func TestFoldDirectoryReportsNoErrorForAPackageThatChecks(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{"r_test.go": "package r\n\nconst a = \"x\"\n\nvar k = a + \"y\"\n"})
	got, err := foldDirectory(dir, []string{"r_test.go"})
	if err != nil || got.typeErr != nil {
		t.Fatalf("err %v, type error %v", err, got.typeErr)
	}
	if !strings.Contains(string(got.files["r_test.go"]), `var k = "xy"`) {
		t.Fatalf("not folded: %q", got.files["r_test.go"])
	}
}

// A testdata tree imports its siblings by their path under the nearest src directory (the layout
// of an analysis test), and those resolve: a constant of a sibling has its value.
func TestFoldDirectoryResolvesASiblingUnderSrc(t *testing.T) {
	root := t.TempDir()
	user := filepath.Join(root, "testdata", "src", "fix", "user")
	sibling := filepath.Join(root, "testdata", "src", "fix", "consts")
	for _, dir := range []string{user, sibling} {
		if err := os.MkdirAll(dir, 0o750); err != nil {
			t.Fatal(err)
		}
	}
	writeFiles(t, sibling, map[string]string{"c.go": "package consts\n\nconst Head = \"AK\" + \"IA\"\n"})
	writeFiles(t, user, map[string]string{"u_test.go": "package user\n\nimport \"fix/consts\"\n\nvar k = consts.Head + \"QR\"\n"})
	got, err := foldDirectory(user, []string{"u_test.go"})
	if err != nil {
		t.Fatal(err)
	}
	if got.typeErr != nil || len(got.unresolved) != 0 {
		t.Fatalf("a sibling must resolve: %v, unresolved %v", got.typeErr, got.unresolved)
	}
	if !strings.Contains(string(got.files["u_test.go"]), `var k = "AKIAQR"`) {
		t.Fatalf("the sibling's constant was not folded: %q", got.files["u_test.go"])
	}
}

// An import of another package of the file's own module resolves from the file's directory, not
// from where the check runs.
func TestFoldDirectoryResolvesAPackageOfTheModuleFromTheFilesDirectory(t *testing.T) {
	root := writeModule(t, map[string]string{
		"consts/c.go":          "package consts\n\nconst Head = \"AK\" + \"IA\"\n",
		"a/testdata/u_test.go": "package user\n\nimport \"example.test/m/consts\"\n\nvar k = consts.Head + \"QR\"\n",
	})
	got, err := foldDirectory(filepath.Join(root, "a", "testdata"), []string{"u_test.go"})
	if err != nil {
		t.Fatal(err)
	}
	if got.typeErr != nil || len(got.unresolved) != 0 {
		t.Fatalf("a package of the module must resolve: %v, unresolved %v", got.typeErr, got.unresolved)
	}
	if !strings.Contains(string(got.files["u_test.go"]), `var k = "AKIAQR"`) {
		t.Fatalf("not folded: %q", got.files["u_test.go"])
	}
}

// An import that resolves nowhere is named, so the residue is known by path.
func TestFoldDirectoryNamesWhatItCannotResolve(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{"r_test.go": "package r\n\nimport \"github.com/nobody/nothing\"\n\nvar k = nothing.X + \"a\"\n"})
	got, err := foldDirectory(dir, []string{"r_test.go"})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.unresolved, []string{"github.com/nobody/nothing"}) {
		t.Fatalf("got %v", got.unresolved)
	}
}

// A name taken from an import that resolves nowhere is a value the fold cannot see: it is reported
// by file, line and import path, and a name of the package itself is not.
func TestFoldDirectoryReportsAUseOfAnUnresolvedImport(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{"r_test.go": "package r\n\nimport \"github.com/nobody/nothing\"\n\nconst local = \"a\"\n\nvar k = local + \"b\"\n\nvar m = nothing.X + \"a\"\n"})
	got, err := foldDirectory(dir, []string{"r_test.go"})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.uses, []string{"r_test.go:9 github.com/nobody/nothing"}) {
		t.Fatalf("got %v", got.uses)
	}
}

func TestVariantForTriesEveryPlatformWhenTheNamedOnesFail(t *testing.T) {
	got, ok, err := variantFor("a_test.go", []byte("//go:build !linux\n\npackage a\n"), testPlatforms)
	if err != nil || !ok {
		t.Fatalf("a constraint another platform satisfies found no variant: %v %v", ok, err)
	}
	if got.goos == "" || got.goos == "linux" {
		t.Fatalf("want a platform other than linux, got %+v", got)
	}
}

// The empty platform is the host's: a constraint on unix holds on a unix host.
func TestVariantForUsesTheHostForTheEmptyPlatform(t *testing.T) {
	if !unixSystems[runtime.GOOS] {
		t.Skip("the host is not a unix system")
	}
	got, ok, err := variantFor("a_test.go", []byte("//go:build unix && neverset\n\npackage a\n"), testPlatforms)
	if err != nil || !ok {
		t.Fatalf("found no variant: %v %v", ok, err)
	}
	if got.tags != "neverset" {
		t.Fatalf("got %+v", got)
	}
}
