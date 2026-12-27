package teamsync

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/matrix/fakehs"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/team"
)

// Plan 00035 Task 2.2: a session that ends says why. The first failure of a streak is not down
// and is not logged, so the health keeps the error that ended the last session and when, for a
// test and an operator to read.
func TestASessionThatEndsLeavesItsErrorAndItsTimeInTheHealth(t *testing.T) {
	w := newWorld(t)
	w.srv.Inject(fakehs.Fault{Method: http.MethodGet, Path: "/sync", Status: http.StatusBadGateway, Body: []byte(`{}`), Times: 1})
	r := w.start()
	r.wait(t)
	h := w.eng.lastHealth()
	if !strings.Contains(h.SessionErr, ": 502") {
		t.Errorf("the session error is %q, want the 502 that ended the session", h.SessionErr)
	}
	if h.SessionErrAtMS == 0 || h.SessionErrAtMS > w.clk.WallMS() {
		t.Errorf("the session error is dated %d, want a time that is set and not after the fake's wall time %d", h.SessionErrAtMS, w.clk.WallMS())
	}
	if h.Down {
		t.Errorf("one failed session is not down: %+v", h)
	}
}

// A session that ends with no failure to say (no error, a cancelled run, a removed team, an
// asked restart) sets nothing and leaves the earlier error as it was: each row is red when its
// own condition in noteSessionEnd is dropped.
func TestASessionEndThatIsNoFailureKeepsTheEarlierError(t *testing.T) {
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	rows := []struct {
		name string
		ctx  context.Context
		err  error
	}{
		{"no error", t.Context(), nil},
		{"a cancelled run", cancelled, context.Canceled},
		{"a removed team", t.Context(), fmt.Errorf("persist: %w", team.ErrRemoved)},
		{"an asked restart", t.Context(), errRestart},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			w := newWorld(t)
			tm := w.newTeam()
			tm.noteSessionEnd(t.Context(), errors.New("planted failure"))
			before := w.eng.lastHealth()
			if !strings.Contains(before.SessionErr, "planted failure") || before.SessionErrAtMS == 0 {
				t.Fatalf("the planted failure is not kept: %+v", before)
			}
			tm.noteSessionEnd(row.ctx, row.err)
			if got := w.eng.lastHealth(); got.SessionErr != before.SessionErr || got.SessionErrAtMS != before.SessionErrAtMS {
				t.Errorf("%s changed the session error from %q to %q", row.name, before.SessionErr, got.SessionErr)
			}
		})
	}
}

// A quiet run has no session error to show.
func TestAQuietRunShowsNoSessionError(t *testing.T) {
	w := newWorld(t)
	r := w.start()
	r.poll(t)
	w.waitHealth(func(h team.Health) bool { return h.LastSyncOKMS != 0 })
	if h := w.eng.lastHealth(); h.SessionErr != "" || h.SessionErrAtMS != 0 {
		t.Errorf("a quiet run shows a session error: %q at %d", h.SessionErr, h.SessionErrAtMS)
	}
}
