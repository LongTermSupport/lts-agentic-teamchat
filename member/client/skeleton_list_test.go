package client

import (
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/engine"
)

// The form ask-human --skeleton prints passes the list-in-one-line check as it stands, so the form
// can never refuse itself.
func TestTheSkeletonPassesTheListLineCheck(t *testing.T) {
	if line, found := engine.ListInOneLine(skeletonText); found {
		t.Errorf("the skeleton's line %d is a list in one line", line)
	}
}
