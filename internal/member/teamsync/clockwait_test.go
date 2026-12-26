package teamsync

import (
	"context"
	"errors"
	"fmt"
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
const clockWaitBound = 90 * time.Second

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
	check(w.t, awaitDueWithin(w.clk, clockWaitBound, d, fn))
}
