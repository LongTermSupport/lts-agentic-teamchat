package teamsync

import (
	"errors"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/testwait"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
)

const (
	// probeNoTimerWithin is how long the probe waits, in real time, for a verdicts timer that the
	// reading says nobody arms: a timer that comes is the reading being wrong, and it comes at
	// once, so a few seconds is long enough for it and short enough to name the wait.
	probeNoTimerWithin = 3 * time.Second
	// probeSessionEndWithin is how long the probe waits for the session's end to show in the
	// health: far below the world's watchdog, so a session that never ends fails by name.
	probeSessionEndWithin = 2 * time.Minute
)

// awaitSessionError waits, for at most probeSessionEndWithin, until a health with a session error
// has been reported, and fails by name when none comes.
func (w *world) awaitSessionError(t *testing.T) {
	t.Helper()
	over := testwait.DoneWithin(t, probeSessionEndWithin)
	for {
		hs := w.eng.healths()
		for _, h := range hs {
			if h.SessionErr != "" {
				return
			}
		}
		select {
		case <-over:
			t.Fatalf("no session error in %+v within %v", hs, probeSessionEndWithin)
		case <-w.eng.healthed:
		}
	}
}

// looksAcrossTheEnd moves the clock through the looks of the verdict loop up to the sync request's
// deadline, where the session ends and the loop that lived under it with it, and returns once the
// next session's verdicts timer is armed. DECLARED STUB: it is the looks alone, which is what the
// tests do today, so the test below is red by its own assertion and not by a compile error.
func (w *world) looksAcrossTheEnd(t *testing.T) {
	t.Helper()
	w.looks(int(requestDeadline / verdictLook))
}

// A verdict loop's looks that cross the session's end carry on into the next session: after the
// look that reaches the deadline, the next verdicts timer is armed once the backoff hold has been
// moved through, and it is waited for on the session's end, which the health shows, and not on a
// timer that lives for the instant the end takes.
func TestTheLooksOfTheVerdictLoopCarryOnIntoTheNextSession(t *testing.T) {
	w := newWorld(t)
	unreadable := func() (*state.Verdict, error) {
		return nil, errors.New("the verdict file could not be read")
	}
	w.startVerdictTeam(t, unreadable)
	w.looksAcrossTheEnd(t)
	// The end is read from the health first, so the look below is at a state that stays: the
	// session is over and the next one's timer is there or it is not.
	w.awaitSessionError(t)
	if err := awaitDueWithin(w.clk, probeNoTimerWithin, verdictLook, "verdicts"); err != nil {
		t.Fatalf("the looks across the session's end left no verdicts timer to look at: %v", err)
	}
}

// Plan 00035 Task 2.1's evidence, a reading held by a test (suspected, shown reachable): when the
// sync request's deadline has fired and the session has ended, the verdict loop that lived under it
// is gone and no verdicts timer is armed until the backoff hold has elapsed and a new session has
// started. A test that waits for the verdicts timer in that state, before it advances the clock
// past the hold, waits for an event only its own next advance releases. The probe is run, its
// result written in the plan, and it is then dropped or becomes the flaky test's fixed form: it is
// not kept.
func TestAVerdictsTimerAfterTheSessionEndedIsArmedOnlyOnceTheBackoffHasElapsed(t *testing.T) {
	w := newWorld(t)
	unreadable := func() (*state.Verdict, error) {
		return nil, errors.New("the verdict file could not be read")
	}
	w.startVerdictTeam(t, unreadable)
	// The last look is the one that reaches the deadline: no session error is in the health before
	// it, so the error the wait finds is the deadline's.
	w.looks(int(requestDeadline/verdictLook) - 1)
	for _, h := range w.eng.healths() {
		if h.SessionErr != "" {
			t.Fatalf("a session error before the deadline: %q", h.SessionErr)
		}
	}
	w.looks(1)
	w.awaitSessionError(t)
	if err := awaitDueWithin(w.clk, probeNoTimerWithin, verdictLook, "verdicts"); err == nil {
		t.Fatal("a verdicts timer was armed after the session ended, before the backoff had elapsed")
	}
	w.clk.Advance(firstBackoff)
	w.awaitDue(verdictLook, "verdicts")
}
