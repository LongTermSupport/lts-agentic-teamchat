package engine

import (
	"errors"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/exits"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// Issue 151: a refused image fetch is told by one of a closed list of reasons, from the exit the
// media fetch gave, so the entry holds no text of the sender's or of the failure.
func TestImageRefusalIsOneOfTheClosedReasons(t *testing.T) {
	team := paths.TeamID{}
	for name, tc := range map[string]struct {
		err  error
		want string
	}{
		"size":        {exits.New(exits.CodeSize, &team, "x"), proto.ImageTooBig},
		"schema":      {exits.New(exits.CodeSchema, &team, "x"), proto.ImageNotImage},
		"not found":   {exits.New(exits.CodeNotFound, &team, "x"), proto.ImageGone},
		"unreachable": {exits.New(exits.CodeUnreachable, &team, "x"), proto.ImageFailed},
		"plain error": {errors.New("connection reset by peer"), proto.ImageFailed},
	} {
		if got := imageRefusal(tc.err); got != tc.want {
			t.Errorf("%s: reason %q, want %q", name, got, tc.want)
		}
	}
}

// The fetches of one delivery share one bound; an image not fetched within it is told as failed.
func TestImageFetchIsBounded(t *testing.T) {
	if imageWait <= 0 || imageWait > time.Minute {
		t.Errorf("imageWait %v is not within (0, 1m]", imageWait)
	}
}
