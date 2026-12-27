package teamsync

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-go-kit/clock"
)

// A wait for a timer nobody armed fails inside its bound and says which wait it was and the due time it
// waited for, so a run on a loaded runner that never gets the event names the missing timer in a minute
// and a half and not as the whole package ending at the watchdog (issue 104).
func TestAClockWaitNobodyArmsFailsByNameInsideItsBound(t *testing.T) {
	clk := clock.NewFake(time.Hour, startMS)
	err := awaitDueWithin(clk, 50*time.Millisecond, time.Second, "(*team).announce")
	if err == nil {
		t.Fatal("a wait for a timer nobody armed returned nil")
	}
	for _, want := range []string{"(*team).announce", "1s", "50ms"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the failure %q does not say %q", err, want)
		}
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("the failure %q does not wrap the bound that ran out", err)
	}
}

// A timer that is armed releases the wait at once, with no error: the bound is only for the one that
// never comes.
func TestAClockWaitIsReleasedByTheTimerItNames(t *testing.T) {
	clk := clock.NewFake(time.Hour, startMS)
	stop := clk.AfterFunc(time.Second, func() {})
	defer stop()
	if err := awaitDueWithin(clk, 10*time.Second, time.Second, ""); err != nil {
		t.Fatalf("a wait whose timer is armed failed: %v", err)
	}
}

// clockWaitBound is how long a clock wait of the world's tests may last: far past the work of any of them,
// and past a loaded runner, but short of the world's watchdog, so one stuck wait fails by name before the
// package is ended.
//
// It is a variable only so that a repeat run of one test can read a short bound from the environment
// (TEAMSYNC_CLOCK_WAIT_BOUND, a duration): a repro aid of Plan 00035 Task 1.1, not the fix, and not a
// bound any run of the suite sets.
var clockWaitBound = clockWaitBoundFromEnv(90 * time.Second)

// clockWaitBoundFromEnv is the bound the environment names, else def. A value that is no duration
// stops the test run by name.
func clockWaitBoundFromEnv(def time.Duration) time.Duration {
	v := os.Getenv("TEAMSYNC_CLOCK_WAIT_BOUND")
	if v == "" {
		return def
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		panic(fmt.Sprintf("TEAMSYNC_CLOCK_WAIT_BOUND %q is no duration: %v", v, err))
	}
	return d
}

// awaitDueWithin waits until a timer is armed due d from now (by the function named fn, "" for any), for
// at most bound. A wait that ran out says which wait it was, the due time it waited for and its bound.
func awaitDueWithin(clk *clock.Fake, bound, d time.Duration, fn string) error {
	ctx, cancel := context.WithTimeout(context.Background(), bound)
	defer cancel()
	if err := clk.AwaitDueFrom(ctx, d, fn); err != nil {
		return fmt.Errorf("no timer due %v from now was armed by %q within %v: %w", d, fn, bound, err)
	}
	return nil
}

// awaitDue is awaitDueWithin for a test of the world, at the world's bound, failing the test by name.
func (w *world) awaitDue(d time.Duration, fn string) {
	w.t.Helper()
	if err := awaitDueWithin(w.clk, clockWaitBound, d, fn); err != nil {
		check(w.t, fmt.Errorf("%w; the world stood: %s", err, w.clockState(d)))
	}
}

// clockState is what the failure of a clock wait says of the world, so that the failure names the
// event and the state it saw: how many timers the fake holds, whether one is due d from now, where the
// fake stands, the meta room's state and whether a join of a side room has been told since.
func (w *world) clockState(d time.Duration) string {
	armed, err := w.clk.Armed(d)
	s := fmt.Sprintf("%d timers armed, one due %v from now: %v (%v), the fake at %v", w.clk.Waiters(), d, armed, err, w.clk.Mono())
	if w.verdictTeam != nil {
		w.verdictTeam.mu.Lock()
		nobodyWaits := w.verdictTeam.joinedWake == nil
		w.verdictTeam.mu.Unlock()
		s += fmt.Sprintf(", the meta room %q, no loop holds a join channel: %v", w.verdictTeam.MetaRoom().State, nobodyWaits)
	}
	return s
}
