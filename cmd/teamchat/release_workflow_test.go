package main

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/testfiles"
)

// The release workflow is what sets Version and SourceDigest, so `teamchat --version` names the
// tag and the tree. A workflow that stops setting either would publish binaries that print
// "devel", or refuse to answer, and nothing else would notice before a consumer did.
func TestTheReleaseWorkflowSetsTheVersionAndChecksIt(t *testing.T) {
	workflow := string(testfiles.Read(t, "../../.github/workflows", "release.yml"))
	for _, want := range []struct{ what, text string }{
		{"the build sets the release tag", `-X main.Version=${TAG}`},
		{"the build sets the source digest", `-X main.SourceDigest=${digest}`},
		{"the build knows the tag", `TAG: ${{ github.ref_name }}`},
		{"the smoke test expects the tag and the digest", `want="$TAG $digest"`},
		{"the smoke test compares teamchat --version with it", `"$got" != "$want"`},
	} {
		if !strings.Contains(workflow, want.text) {
			t.Errorf("release.yml: %s: it has no %q", want.what, want.text)
		}
	}
}
