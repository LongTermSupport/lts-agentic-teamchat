package teamsync

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-go-kit/clock"
)

// A wait for a timer nobody armed fails inside its bound and says which wait it was and how many timers
// the clock did hold, so a run on a loaded runner that never gets the event names the missing timer in
// a minute and a half and not as the whole package ending at the watchdog (issue 104).
func TestAClockWaitNobodyArmsFailsByNameInsideItsBound(t *testing.T) {
	clk := clock.NewFake(time.Hour, startMS)
	start := time.Now()
	err := awaitDueWithin(clk, 50*time.Millisecond, time.Second, "(*team).announce")
	if err == nil {
		t.Fatal("a wait for a timer nobody armed returned nil")
	}
	for _, want := range []string{"(*team).announce", "1s", "0 timers armed"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the failure %q does not say %q", err, want)
		}
	}
	if took := time.Since(start); took > 10*time.Second {
		t.Errorf("the wait ran %v past its bound of 50ms", took)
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
const clockWaitBound = 90 * time.Second

// awaitDueWithin waits until a timer is armed due d from now (by the function named fn, "" for any), for
// at most bound. A wait that ran out says which wait it was and how many timers the clock did hold.
func awaitDueWithin(clk *clock.Fake, bound, d time.Duration, fn string) error {
	ctx, cancel := context.WithTimeout(context.Background(), bound)
	defer cancel()
	if err := clk.AwaitDueFrom(ctx, d, fn); err != nil {
		return fmt.Errorf("no timer due %v from now was armed by %q within %v (%d timers armed): %w", d, fn, bound, clk.Waiters(), err)
	}
	return nil
}

// awaitDue is awaitDueWithin for a test of the world, at the world's bound, failing the test by name.
func (w *world) awaitDue(d time.Duration, fn string) {
	w.t.Helper()
	check(w.t, awaitDueWithin(w.clk, clockWaitBound, d, fn))
}
