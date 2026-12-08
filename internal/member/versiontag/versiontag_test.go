package versiontag

import "testing"

// Is is what a caller that reads `--version` accepts before the digest: exactly what the binary
// prints, a release tag or devel.
func TestIs(t *testing.T) {
	for tag, want := range map[string]bool{
		"devel":       true,
		"v0.1.0":      true,
		"v10.20.30":   true,
		"":            false,
		"main":        false,
		"v0.1.0-rc1":  false,
		"v1.2":        false,
		"0.1.0":       false,
		"v0.1.0 x":    false,
		" v0.1.0":     false,
		"v0.1.0\n":    false,
		"Devel":       false,
		"development": false,
	} {
		if got := Is(tag); got != want {
			t.Errorf("Is(%q) = %v, want %v", tag, got, want)
		}
	}
}

// A release tag is v<major>.<minor>.<patch> and devel is not one.
func TestRelease(t *testing.T) {
	for tag, want := range map[string]bool{"v0.1.0": true, "devel": false, "v1": false, "": false} {
		if got := Release(tag); got != want {
			t.Errorf("Release(%q) = %v, want %v", tag, got, want)
		}
	}
}
