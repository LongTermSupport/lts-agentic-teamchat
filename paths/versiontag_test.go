package paths

import "testing"

// IsVersionTag is what a caller that reads `--version` accepts before the digest: exactly what
// the binary prints, a release tag or devel.
func TestIsVersionTag(t *testing.T) {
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
		"development": false,
	} {
		if got := IsVersionTag(tag); got != want {
			t.Errorf("IsVersionTag(%q) = %v, want %v", tag, got, want)
		}
	}
}
