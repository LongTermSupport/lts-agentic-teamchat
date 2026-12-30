package engine

import (
	"context"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/records"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/wire"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
)

var refusedSecond = state.RefusedClaude{PID: 5151, StartTicks: 120, AtMS: startWall, Count: 3}

// A refused second Claude Code the link tells the engine reaches status.json, with whether the
// run's own Claude Code is gone, asked of the link each time status is built (issue 183).
func TestARefusedSecondClaudeReachesStatusJSON(t *testing.T) {
	gone := false
	w := newWorldWith(t, state.DeliveryWait, func(c *Config) { c.FirstClaudeGone = func() bool { return gone } }, func(*Engine) {})
	if got := w.status(); got.SecondClaude != nil {
		t.Fatalf("status.json has second_claude %+v before any refusal", got.SecondClaude)
	}
	check(t, w.e.SetSecondClaude(t.Context(), refusedSecond))
	want := state.StatusSecondClaude{PID: 5151, AtMS: startWall, Count: 3}
	if got := w.status().SecondClaude; got == nil || *got != want {
		t.Fatalf("second_claude = %+v, want %+v", got, want)
	}
	gone = true
	again := refusedSecond
	again.Count++
	check(t, w.e.SetSecondClaude(t.Context(), again))
	want.Count, want.FirstGone = 4, true
	if got := w.status().SecondClaude; got == nil || *got != want {
		t.Fatalf("second_claude = %+v, want %+v", got, want)
	}
}

// What the engine is started with from session.json shows from the first status, and an engine
// with no way to tell whether the first Claude Code is gone does not say it is.
func TestAStartedEngineShowsTheRefusalSessionJSONHolds(t *testing.T) {
	r := refusedSecond
	w := newWorldWith(t, state.DeliveryWait, func(c *Config) { c.SecondClaude = &r }, func(*Engine) {})
	got := w.status().SecondClaude
	if got == nil || got.PID != 5151 || got.FirstGone {
		t.Fatalf("second_claude = %+v", got)
	}
}

// Status names the refusal on each team's row, as a problem with the next step, and says when the
// first Claude Code is gone that only a new run takes deliveries again.
func TestStatusNamesTheRefusedSecondClaudeAsAProblem(t *testing.T) {
	gone := false
	w := newWorldWith(t, state.DeliverySocket, func(c *Config) { c.FirstClaudeGone = func() bool { return gone } }, func(*Engine) {})
	ops := tid(t, "ops")
	w.sendingUnder(ops, w.newStore(ops), coordinatorRoster(ops))
	row := func() records.Team {
		t.Helper()
		_, out := w.serve(t.Context(), wire.OpStatus, wire.TeamsArgs{})
		for _, r := range out.recs {
			if tm, ok := r.(records.Team); ok {
				return tm
			}
		}
		t.Fatalf("no team row in %+v", out.recs)
		return records.Team{}
	}
	if p := row().Problems; len(p) != 0 {
		t.Fatalf("problems before any refusal: %+v", p)
	}
	check(t, w.e.SetSecondClaude(t.Context(), refusedSecond))
	p := row().Problems
	if len(p) != 1 || !strings.Contains(p[0].What, "second Claude Code") || !strings.Contains(p[0].What, "5151") ||
		!strings.Contains(p[0].What, "at least 3 times") || strings.Contains(p[0].What, "start a new run") || p[0].Fix == "" {
		t.Fatalf("problems with a refused second Claude Code: %+v", p)
	}
	gone = true
	check(t, w.e.SetSecondClaude(t.Context(), refusedSecond))
	if p := row().Problems; len(p) != 1 || !strings.Contains(p[0].What, "first Claude Code has ended") || !strings.Contains(p[0].Fix, "new run") {
		t.Fatalf("problems once the first Claude Code is gone: %+v", p)
	}
}

func TestAnEndedEngineTakesNoRefusal(t *testing.T) {
	w := newWorld(t, state.DeliveryWait)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := w.e.SetSecondClaude(ctx, refusedSecond); err == nil {
		t.Fatal("a refusal taken on an ended context")
	}
}
