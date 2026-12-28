package teamsync

import (
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/matrix/fakehs"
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

// reachLooksBound is how many looks of fake time the search for a held sync's deadline may use: the
// long poll the sync before it ends with, the deadline of the held one, and a few looks over.
const reachLooksBound = int((longPoll+requestDeadline)/verdictLook) + 4

// holdTheNextSync holds the sync requests the seat sends from now on at the homeserver, so one of
// them is in flight past its deadline, which a sync answered after the long poll never is.
func (w *world) holdTheNextSync() *fakehs.Gate {
	w.t.Helper()
	// The sync the member has in flight is the long poll the fake homeserver arms when it
	// receives it, and only fake time ends it: the gate is put up once that timer is armed, so
	// the next sync is the one after it and no quick sync of the member's start reaches the gate.
	w.awaitDue(longPoll, "sync")
	return w.srv.Gate(http.MethodGet, "/sync")
}

// lookToTheHeldDeadline moves the clock on the looks of the verdict loop until a held sync has
// arrived at g and the record of the fake shows its deadline within the next look, and returns
// there, before that look. The bound is a number of looks of fake time: a held sync that does
// not come, or a deadline that is not in reach by then, fails the test by name.
func (w *world) lookToTheHeldDeadline(t *testing.T, g *fakehs.Gate) {
	t.Helper()
	rec := newLookRecord(g)
	for look := range reachLooksBound {
		due, err := deadlineAhead(w.clk.Trace(256), w.clk.Mono(), verdictLook)
		if err != nil {
			t.Fatalf("the record of the fake clock cannot be read: %v", err)
		}
		rec.look(look, w.clk.Mono(), w.syncRequests(), due != "")
		if rec.arrivals > 0 && due != "" {
			t.Logf("the held sync's deadline came in reach at look %d; %s", look, rec.text())
			return
		}
		w.looks(1)
	}
	t.Fatalf("within %d looks (%v of fake time) no held sync's deadline came in reach; "+
		"a held sync arrived: %v, the fake at %v; %s;\n%s\n"+
		"the fake's own record, last 40, oldest first:\n  %s",
		reachLooksBound, time.Duration(reachLooksBound)*verdictLook, rec.arrivals > 0, w.clk.Mono(),
		sessionEnd(w.verdictTeam), rec.text(), strings.Join(w.clk.Trace(40), "\n  "))
}

// crossTheHeldDeadline moves the clock the one look that reaches the held sync's deadline, waits
// for the session's end to show in the health, and then lets the later syncs through.
func (w *world) crossTheHeldDeadline(t *testing.T, g *fakehs.Gate) {
	t.Helper()
	w.awaitDue(verdictLook, "verdicts")
	w.clk.Advance(verdictLook)
	w.awaitSessionError(t)
	g.Open()
}

// looksAcrossTheEnd moves the clock through the looks of the verdict loop up to the held sync
// request's deadline, where the session ends and the loop that lived under it with it, moves it
// through the backoff hold, and returns once the next session's verdicts timer is armed.
func (w *world) looksAcrossTheEnd(t *testing.T) {
	t.Helper()
	g := w.holdTheNextSync()
	w.lookToTheHeldDeadline(t, g)
	w.crossTheHeldDeadline(t, g)
	w.moveThroughTheBackoff()
	w.awaitDue(verdictLook, "verdicts")
}

// moveThroughTheBackoff waits for the backoff hold the session's end starts to be armed, a timer
// due the first backoff from now (the world's jitter is zero) and armed in Team.backoff, and only
// then moves the clock through it, so the advance never comes before the hold it is meant to cross.
func (w *world) moveThroughTheBackoff() {
	w.t.Helper()
	w.awaitDue(firstBackoff, "backoff")
	w.clk.Advance(firstBackoff)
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
	g := w.holdTheNextSync()
	w.lookToTheHeldDeadline(t, g)
	for _, h := range w.eng.healths() {
		if h.SessionErr != "" {
			t.Fatalf("a session error before the deadline: %q", h.SessionErr)
		}
	}
	w.crossTheHeldDeadline(t, g)
	if err := awaitDueWithin(w.clk, probeNoTimerWithin, verdictLook, "verdicts"); err == nil {
		t.Fatal("a verdicts timer was armed after the session ended, before the backoff had elapsed")
	}
	w.moveThroughTheBackoff()
	w.awaitDue(verdictLook, "verdicts")
}
