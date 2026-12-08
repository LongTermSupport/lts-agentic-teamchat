package keeper

import "testing"

// The kit's `--version` is one line: its digest alone (a kit built without a release tag), or
// the release tag, a space and the digest. The digest is the last field either way.
func TestKitDigestLine(t *testing.T) {
	for _, c := range []struct {
		name, out string
		want      string
		ok        bool
	}{
		{"the bare digest", digest + "\n", digest, true},
		{"a tag and the digest", "v0.1.0 " + digest + "\n", digest, true},
		{"a development build and the digest", "devel " + digest + "\n", digest, true},
		{"two lines", digest + "\n" + digest + "\n", "", false},
		{"two lines with a tag", "v0.1.0 " + digest + "\n" + digest + "\n", "", false},
		{"no digest", "teamchat\n", "", false},
		{"a tag and no digest", "v0.1.0 teamchat\n", "", false},
		{"the digest first", digest + " v0.1.0\n", "", false},
		{"no newline", digest, "", false},
		{"a tag, no newline", "v0.1.0 " + digest, "", false},
		{"empty", "", "", false},
		{"a trailing space", "v0.1.0 " + digest + " \n", "", false},
		{"an empty tag", " " + digest + "\n", "", false},
		{"a tag that is not a release", "main " + digest + "\n", "", false},
		{"a tag with a pre-release suffix", "v0.1.0-rc1 " + digest + "\n", "", false},
		{"a tag with text after it", "v0.1.0 extra " + digest + "\n", "", false},
		{"a tag that is not a version", "v1.2 " + digest + "\n", "", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, ok := kitDigestLine([]byte(c.out))
			if got != c.want || ok != c.ok {
				t.Errorf("kitDigestLine(%q) = %q, %v; want %q, %v", c.out, got, ok, c.want, c.ok)
			}
		})
	}
}
