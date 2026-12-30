package teamsync

import (
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
)

// Plan 00003 Task 3.3 unit 3b: a hold on a word is kept across a restart of the session only while the
// restart is short. A connection that is away for longer than the hold has not watched the word
// for that long, so the first look after it starts the hold over: a below is never posted from the
// first look after a gap.
func TestAHoldIsCarriedAcrossARestartOnlyWhileTheGapIsShort(t *testing.T) {
	hold := verdictSettle.Milliseconds()
	cases := []struct {
		name      string
		held      string
		heldSince int64
		lastLook  int64
		now       int64
		want      string
		wantSince int64
	}{
		{"no hold to carry", "", 0, 100, 200, "", 0},
		{"a drop much shorter than the hold keeps it", state.VerdictBelow, 1_000, 5_000, 10_000, state.VerdictBelow, 1_000},
		{"a gap of exactly the hold keeps it", state.VerdictBelow, 1_000, 5_000, 5_000 + hold, state.VerdictBelow, 1_000},
		{"a gap one millisecond past the hold starts it over", state.VerdictBelow, 1_000, 5_000, 5_000 + hold + 1, "", 0},
		{"a drop of ten minutes starts it over", state.VerdictBelow, 1_000, 5_000, 5_000 + int64(10*time.Minute/time.Millisecond), "", 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			held, since := carriedHold(c.held, c.heldSince, c.lastLook, c.now)
			if held != c.want || since != c.wantSince {
				t.Fatalf("carried hold = %q since %d, want %q since %d", held, since, c.want, c.wantSince)
			}
		})
	}
}

// A below that was held for most of the hold, then lost the connection for longer than the hold, is
// not posted at the first look after it: the poster restarts the hold from that look.
func TestABelowIsNotPostedFromTheFirstLookAfterALongGap(t *testing.T) {
	hold := verdictSettle.Milliseconds()
	p := newVerdictPoster()
	p.held, p.heldSince = carriedHold(state.VerdictBelow, 0, hold-5_000, hold-5_000+hold+1)
	if word, post := p.stepWord(hold-5_000+hold+1, state.VerdictBelow); post {
		t.Fatalf("the first look after a gap longer than the hold posted %q", word)
	}
}
