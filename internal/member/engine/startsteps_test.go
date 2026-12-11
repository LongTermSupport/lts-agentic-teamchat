package engine

import (
	"errors"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/testkit/leakcheck"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/records"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/team"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/wire"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
)

// Plan 00012: a start-up step whose failure is logged and passed over leaves a seat that looks
// healthy. The team goroutine that ends in an error is a team that is down, with its cause.
func TestATeamGoroutineThatEndsInAnErrorIsShownDown(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	f := w.fake(ops)
	f.ignore = make(chan struct{})
	w.held(ops)
	if w.status().Teams[0].Down {
		t.Fatal("the team is down before its goroutine ended")
	}
	close(f.ignore)
	leakcheck.Poll(t, func() bool { return w.status().Teams[0].Down })
	var cause string
	w.local(func() { cause = w.e.teams[ops].health.DownCause })
	if !strings.Contains(cause, "the team ended on its own") {
		t.Fatalf("the cause shown = %q", cause)
	}
}

// A team no goroutine could be made for is stopped (bundle), and the log says why.
func TestATeamWithNoGoroutineIsStoppedAndSaysWhy(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	w.newTeamErr = errors.New("the seat watch is refused")
	w.add(ops, nil)
	row := w.status().Teams[0]
	if row.Failed == nil || *row.Failed != state.FailedBundle {
		t.Fatalf("a team with no goroutine is not shown stopped with the bundle failure: %+v", row)
	}
	if !strings.Contains(w.log.String(), "the seat watch is refused") {
		t.Fatalf("link.log = %q", w.log.String())
	}
	tm, ok := w.statusRecords(&ops)[0].(records.Team)
	if !ok || len(tm.Problems) != 1 || !strings.Contains(tm.Problems[0].What, "the seat watch is refused") {
		t.Fatalf("status does not name why the team is stopped: %+v", tm)
	}
}

// A seat.json that does not read stops the team, and the problem status shows names why.
func TestABundleThatDoesNotReadIsNamedInTheProblem(t *testing.T) {
	got := teamProblems(teamView{id: tid(t, "ops"), health: team.Health{Stopped: "bundle"}, bundleErr: "seat.json is team dev's"})
	if len(got) != 1 || !strings.Contains(got[0].What, "seat.json is team dev's") {
		t.Fatalf("problems %+v", got)
	}
	if got := teamProblems(teamView{id: tid(t, "ops"), health: team.Health{Stopped: "bundle"}}); len(got) != 1 || strings.Contains(got[0].What, "()") {
		t.Fatalf("without a cause %+v", got)
	}
}

// A session registration the link owes the engine is a seat that cannot receive: the team is down
// in status.json and in status, with a problem that says so, until the engine takes the facts
// (issue 112).
func TestASeatWhoseSessionRegistrationIsOwedIsShownDown(t *testing.T) {
	var owed atomic.Bool
	w := newWorldWith(t, state.DeliverySocket, func(c *Config) {
		c.SeatHolds = func() []SeatHold {
			if owed.Load() {
				return []SeatHold{{Cause: "the session's registration is owed to the engine, so this seat cannot receive", Fix: "none: the link gives it again"}}
			}
			return nil
		}
	}, func(*Engine) {})
	ops := tid(t, "ops")
	w.held(ops)
	if w.status().Teams[0].Down {
		t.Fatal("down with nothing owed")
	}
	owed.Store(true)
	w.local(w.e.publish)
	if !w.status().Teams[0].Down {
		t.Fatalf("status.json shows the seat up while its registration is owed: %+v", w.status().Teams[0])
	}
	tm, ok := w.statusRecords(&ops)[0].(records.Team)
	if !ok || !tm.Down || len(tm.Problems) != 1 || !strings.Contains(tm.Problems[0].What, "cannot receive") {
		t.Fatalf("status record = %+v", tm)
	}
	var sent []wire.State
	w.local(func() { sent = append(sent, w.e.sent[ops]) })
	if sent[0].Down == nil || !strings.Contains(*sent[0].Down, "registration") {
		t.Fatalf("the keeper's report = %+v", sent[0])
	}
	owed.Store(false)
	w.local(w.e.publish)
	if w.status().Teams[0].Down {
		t.Fatal("still down once nothing is owed")
	}
}

// Every taking of the session's facts, a hook's view or the link's own, tells the link which
// were taken, in the engine's own turn, so the link's debt clears when the status shows it.
func TestTakingTheSessionTellsTheLink(t *testing.T) {
	var taken atomic.Int64
	w := newWorldWith(t, state.DeliverySocket, func(c *Config) { c.SessionTaken = taken.Store }, func(*Engine) {})
	check(t, w.e.SetSession(t.Context(), SessionFacts{Seq: 3}))
	if taken.Load() != 3 {
		t.Fatalf("taken = %d, want 3", taken.Load())
	}
	_, err := w.e.HookViewWith(t.Context(), SessionFacts{Seq: 5})
	check(t, err)
	if taken.Load() != 5 {
		t.Fatalf("taken = %d, want 5", taken.Load())
	}
}

// Facts numbered below the last taken are dropped, and so are not told taken again.
func TestStaleSessionFactsAreNotToldTaken(t *testing.T) {
	var taken atomic.Int64
	w := newWorldWith(t, state.DeliverySocket, func(c *Config) { c.SessionTaken = taken.Store }, func(*Engine) {})
	check(t, w.e.SetSession(t.Context(), SessionFacts{Seq: 4}))
	check(t, w.e.SetSession(t.Context(), SessionFacts{Seq: 2}))
	if taken.Load() != 4 {
		t.Fatalf("taken = %d, want 4", taken.Load())
	}
}

// A hold the link names is a seat that is down with the cause in status.json, in the keeper's
// report and as one problem each, and Refresh shows a hold that changed with no engine change
// of its own; a hold released shows the seat up again.
func TestEachHoldIsShownAndRefreshShowsAChange(t *testing.T) {
	var holds atomic.Pointer[[]SeatHold]
	w := newWorldWith(t, state.DeliverySocket, func(c *Config) {
		c.SeatHolds = func() []SeatHold {
			if h := holds.Load(); h != nil {
				return *h
			}
			return nil
		}
	}, func(*Engine) {})
	ops := tid(t, "ops")
	w.held(ops)
	set := []SeatHold{{Cause: "the operator signal is unreadable", Fix: "send it again"}, {Cause: "the membership notice cannot be told", Fix: "fix the handle"}}
	holds.Store(&set)
	check(t, w.e.Refresh(t.Context()))
	if !w.status().Teams[0].Down {
		t.Fatalf("status.json shows the seat up while held: %+v", w.status().Teams[0])
	}
	tm, ok := w.statusRecords(&ops)[0].(records.Team)
	if !ok || !tm.Down || len(tm.Problems) != 2 || tm.Problems[0].Fix != "send it again" || !strings.Contains(tm.Problems[1].What, "membership notice") {
		t.Fatalf("status record = %+v", tm)
	}
	var sent wire.State
	w.local(func() { sent = w.e.sent[ops] })
	if sent.Down == nil || !strings.Contains(*sent.Down, "operator signal") || !strings.Contains(*sent.Down, "membership notice") {
		t.Fatalf("the keeper's report = %+v", sent)
	}
	holds.Store(nil)
	check(t, w.e.Refresh(t.Context()))
	if w.status().Teams[0].Down {
		t.Fatal("still down with nothing held")
	}
}
