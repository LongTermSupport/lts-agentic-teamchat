package teamsync

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-go-kit/clock"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/matrix/fakehs"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/team"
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
	probeSessionEndWithin = testwait.Budget
)

// awaitSessionError waits, for at most probeSessionEndWithin, until a health with a session error
// has been reported, and fails by name when none comes.
func (w *world) awaitSessionError(t *testing.T) {
	t.Helper()
	over := testwait.DoneWithin(t, probeSessionEndWithin)
	if err := sessionErrorWithin(over, w.eng.healths, w.eng.healthed, w.log.String); err != nil {
		t.Fatal(err)
	}
}

// awaitNoVerdictsTimer waits out probeNoTimerWithin for a verdicts timer and answers the error
// of the wait: nil says a timer was armed.
func awaitNoVerdictsTimer(clk *clock.Fake) error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		select {
		case <-testwait.Window(probeNoTimerWithin):
			cancel()
		case <-ctx.Done():
		}
	}()
	return clk.AwaitDueFrom(ctx, verdictLook, "verdicts")
}

// teamLogShown is how many of the team's last log lines the failure of the wait names.
const teamLogShown = 20

// sessionErrorWithin loops until a health with a session error has been reported, which is no
// error, or over is closed, which is an error that names the healths seen and the team's log.
func sessionErrorWithin(over <-chan struct{}, healths func() []team.Health, healthed <-chan struct{},
	teamLog func() string,
) error {
	for {
		hs := healths()
		for _, h := range hs {
			if h.SessionErr != "" {
				return nil
			}
		}
		select {
		case <-over:
			return fmt.Errorf("no session error in %+v within %v; %s",
				hs, probeSessionEndWithin, teamLogNamed(teamLog(), teamLogShown))
		case <-healthed:
		}
	}
}

// teamLogNamed is the text that names the last n lines of the team's log, oldest first, with the
// count of all its lines. It says what the team logged and not why: a log with no line that
// explains the wait is named as it is.
func teamLogNamed(text string, n int) string {
	var lines []string
	if text != "" {
		lines = strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	}
	shown := lines
	if len(shown) > n {
		shown = shown[len(shown)-n:]
	}
	var b strings.Builder
	fmt.Fprintf(&b, "the team's log: %d lines logged; this is what the team logged, not why "+
		"(the last %d, oldest first):", len(lines), len(shown))
	for _, l := range shown {
		fmt.Fprintf(&b, "\n  %s", l)
	}
	return b.String()
}

// reachLooksAfterArrival is how many looks of fake time the held sync's deadline may need once the
// sync has arrived: the deadline is requestDeadline from the arrival, so it comes in reach at the
// look before it, eight looks on, and two looks more are the margin.
const reachLooksAfterArrival = int(requestDeadline/verdictLook) + 2

// handleHoldMax is the longest fake time the member's handle of a sync answer is held at the
// team's judging slot, which a test's fixture holds for it (twelve looks of the verdict loop).
const handleHoldMax = 12 * verdictLook

// arrivalHorizon is how far ahead of now an armed timer can still move the member's next sync: the
// long poll that ends before the next sync is sent, and the longest hold of the handle after it.
// A timer due later than that cannot be what the next arrival waits for, by arithmetic.
const arrivalHorizon = longPoll + handleHoldMax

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
// there, before that look. The sync's arrival is an event in real time, so no count of looks
// stands for it: a look is taken only while a timer is pending that a look alone can fire (the
// long poll of the sync before it, a release a test arms); with none pending the wait is on the
// arrival itself, inside the world's clock-wait bound. From the arrival the deadline gets
// reachLooksAfterArrival looks. A held sync that does not come, or a deadline not in reach by
// then, fails the test by name.
func (w *world) lookToTheHeldDeadline(t *testing.T, g *fakehs.Gate) {
	t.Helper()
	rec := newLookRecord(g)
	gone := testwait.DoneWithin(t, clockWaitBound)
	// g keeps the member's sync from the homeserver, so these looks cannot wait for it to be held.
	w.syncAway = true
	defer func() { w.syncAway = false }()
	for look := 0; ; {
		// The arrivals are read before the record, so an arrival counted here has its deadline in it,
		// and the sync before it has ended (issue 211).
		rec.drain(look)
		trace := w.clk.Trace(256)
		due, err := syncDeadlineAhead(trace, w.clk.Mono(), verdictLook)
		if err != nil {
			t.Fatalf("the record of the fake clock cannot be read: %v", err)
		}
		pending, err := pendingEvents(trace, w.clk.Mono(), arrivalHorizon)
		if err != nil {
			t.Fatalf("the record of the fake clock cannot be read: %v", err)
		}
		rec.look(look, w.clk.Mono(), w.syncRequests(), due != "", pending)
		select {
		case <-gone:
			w.failTheSearch(t, rec, fmt.Sprintf("within the world's bound of %v of real time, "+
				"the timers armed within the horizon being %v", clockWaitBound, pending))
		default:
		}
		switch {
		case rec.arrivals > 0 && due != "":
			t.Logf("the held sync's deadline came in reach at look %d; %s", look, rec.text())
			return
		case rec.arrivals > 0 && look-rec.firstAt >= reachLooksAfterArrival:
			w.failTheSearch(t, rec, fmt.Sprintf("within %d looks of its arrival (look %d)",
				reachLooksAfterArrival, rec.firstAt))
		case rec.arrivals == 0 && len(pending) == 0:
			if !rec.await(look, gone) {
				w.failTheSearch(t, rec, fmt.Sprintf("no held sync arrived within the world's bound of %v, "+
					"and no timer was pending that a look could fire", clockWaitBound))
			}
		default:
			w.looks(1)
			look++
		}
	}
}

// failTheSearch fails the search for a held sync's deadline: why it gave up, the record of its
// looks, the session's end and the fake's own last forty lines.
func (w *world) failTheSearch(t *testing.T, rec *lookRecord, why string) {
	t.Helper()
	t.Fatalf("no held sync's deadline came in reach %s; a held sync arrived: %v, "+
		"the fake at %v; %s;\n%s\nthe fake's own record, last 40, oldest first:\n  %s",
		why, rec.arrivals > 0, w.clk.Mono(), sessionEnd(w.verdictTeam), rec.text(),
		strings.Join(w.clk.Trace(40), "\n  "))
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
	if err := awaitDueWithin(w.clk, testwait.Budget, verdictLook, "verdicts"); err != nil {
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
	if err := awaitNoVerdictsTimer(w.clk); err == nil {
		t.Fatal("a verdicts timer was armed after the session ended, before the backoff had elapsed")
	}
	w.moveThroughTheBackoff()
	w.awaitDue(verdictLook, "verdicts")
}
