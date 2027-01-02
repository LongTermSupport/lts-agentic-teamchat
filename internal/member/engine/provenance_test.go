package engine

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/exits"
)

// A provenance refusal names the next step for a commit pushed on a branch other than the default.
func TestTheProvenanceRefusalSaysHowToNameTheBranch(t *testing.T) {
	got := exits.New(exits.CodeProvenance, nil, msgProvenance).Error()
	for _, want := range []string{"default branch", "--branch", "merge it"} {
		if !strings.Contains(got, want) {
			t.Errorf("the refusal says no %q: %q", want, got)
		}
	}
}
