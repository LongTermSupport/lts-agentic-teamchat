package teamsync

import (
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
)

// Plan 00035 Task 3.1: the looks of a test move the fake clock, and a request of the team's session
// that is in flight has a limit on that same clock. A look that carries the clock past the limit of
// a request still in flight ends the session with the request's own timeout, and the verdict loop
// that lives in the session goes with it. The test below holds a sync at the homeserver and moves
// the clock by looks past that sync's limit; the session must still be there at the end of it.

const (
	// driveLooks is how many looks the clock is moved by while the sync is held: more than the sync's
	// limit (its hold, thirty seconds, and its grace, fifteen) over a look of five seconds.
	driveLooks = 12
	// driveAnswer is how long, in real time, a look waits for the team's verdict loop to arm its next
	// timer before the test fails by name.
	driveAnswer = 5 * time.Second
)

func TestLooksPastAHeldSyncsLimitDoNotEndTheSession(t *testing.T) {
	w := newWorld(t)
	w.startVerdictTeam(t, func() (*state.Verdict, error) {
		return nil, errors.New("the verdict file could not be read")
	})
	held := w.srv.Gate(http.MethodGet, "/sync")
	t.Cleanup(held.Open)
	arrived := false
	for look := 0; look < driveLooks && !arrived; look++ {
		w.driveLook(t, look)
		select {
		case <-held.Arrived():
			arrived = true
		case <-time.After(announcePoll):
		}
	}
	if !arrived {
		t.Fatalf("the team sent no sync to hold in %d looks of %v", driveLooks, verdictLook)
	}
	for look := 0; look < driveLooks; look++ {
		w.driveLook(t, look)
	}
	if h := w.verdictTeam.healthNow(); h.SessionErr != "" {
		t.Fatalf("the clock was moved past the limit of a sync in flight and the session ended: %s",
			sessionEnd(w.verdictTeam))
	}
}

// driveLook moves the clock by one look of the verdict loop, after the loop has armed the timer of
// that look, and fails by name when the loop has none within driveAnswer of real time: the session
// that holds the loop has gone.
func (w *world) driveLook(t *testing.T, look int) {
	t.Helper()
	if err := awaitDueWithin(w.clk, driveAnswer, verdictLook, "verdicts"); err != nil {
		t.Fatalf("look %d: the verdict loop armed no timer: %v; %s", look, err, sessionEnd(w.verdictTeam))
	}
	w.clk.Advance(verdictLook)
}
