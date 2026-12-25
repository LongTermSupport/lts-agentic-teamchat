package rules

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A file out of the default load is loaded again as the platform and tags that satisfy it: the
// constraint's //go:build line (or its // +build lines), and the GOOS and GOARCH its name carries.

func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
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
	got, typeErr, err := foldDirectory(dir, []string{"r_test.go"})
	if err != nil {
		t.Fatal(err)
	}
	if typeErr == nil {
		t.Fatal("the unresolved import is an error the caller must hear of")
	}
	if !strings.Contains(string(got["r_test.go"]), `var k = "AKIAQR"`) {
		t.Fatalf("the named constants were not folded: %q", got["r_test.go"])
	}
}

func TestFoldDirectoryReportsNoErrorForAPackageThatChecks(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{"r_test.go": "package r\n\nconst a = \"x\"\n\nvar k = a + \"y\"\n"})
	got, typeErr, err := foldDirectory(dir, []string{"r_test.go"})
	if err != nil || typeErr != nil {
		t.Fatalf("err %v, type error %v", err, typeErr)
	}
	if !strings.Contains(string(got["r_test.go"]), `var k = "xy"`) {
		t.Fatalf("not folded: %q", got["r_test.go"])
	}
}
