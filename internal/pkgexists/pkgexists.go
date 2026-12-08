// Package pkgexists is the check a guard runs on the package paths it names. A guard that
// forbids or requires an import by a path written in the test cannot fail once the package has
// moved or been renamed: it passes for the wrong reason. Named fails for each path no package
// answers to, so such a guard goes red where it would have gone hollow.
package pkgexists

import "go/build"

// T is what Named needs of a test; *testing.T and testing.TB satisfy it.
type T interface {
	Helper()
	Errorf(format string, args ...any)
}

// Named reports, through t, each of paths that is not an importable package: the standard
// library's, this module's or a required module's, found as the go command finds an import path
// (so a directory that holds no Go file of its own is no package). A path in the form of an
// import path is what a guard names; a suffix or a fragment of one is not a package and is reported.
func Named(t T, paths ...string) {
	t.Helper()
	for _, p := range paths {
		if _, err := build.Default.Import(p, ".", 0); err != nil {
			t.Errorf("a guard names %q, which is no package: %v", p, err)
		}
	}
}
