package teamsync

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"
)

// Plan 00035 Task 3.1: the looks of a test move the fake clock, and a request of the team's
// session that is in flight has a limit on that same clock. A look that carries the clock past the
// limit of a request still in flight ends the session with the request's own timeout, which the
// code is right to do; the defect is the driver, which had no rule against it. The driver's rule
// is these functions: before a look of d from now, name the request deadline the look would fire,
// and wait for that request to finish, inside a bound, or fail by name.

// dueTimers counts the timers the record shows at one due time.
type dueTimers struct {
	armed, ended int
	request      bool
}

// deadlineAhead is the due time of a request deadline of the client (a timer armed at client.go)
// that is still armed in the fake's record and that a look of d from now, the fake standing at
// now, would fire; "" when there is none. The record gives each fire and cancel by its due time
// alone, so when two timers are armed at one due and fewer lines than timers have ended it, the
// deadline is named: a needless wait is harmless, a hidden deadline is the defect. A due the
// record gives in a form that is no duration is named too, for the same reason. The fake keeps
// the last 256 events, so a deadline armed before that window is not seen.
func deadlineAhead(trace []string, now, d time.Duration) string {
	byDue := map[string]*dueTimers{}
	var order []string
	slot := func(due string) *dueTimers {
		if byDue[due] == nil {
			byDue[due] = &dueTimers{}
			order = append(order, due)
		}
		return byDue[due]
	}
	for _, line := range trace {
		if rest, ok := strings.CutPrefix(line, "armed due "); ok {
			due, _, _ := strings.Cut(rest, " ")
			s := slot(due)
			s.armed++
			s.request = s.request || strings.Contains(line, " at client.go:")
			continue
		}
		for _, end := range []string{"fired due ", "cancelled due "} {
			if rest, ok := strings.CutPrefix(line, end); ok {
				due, _, _ := strings.Cut(rest, ",")
				slot(due).ended++
			}
		}
	}
	for _, due := range order {
		s := byDue[due]
		if !s.request || s.ended >= s.armed {
			continue
		}
		at, err := time.ParseDuration(due)
		if err != nil || at <= now+d {
			return due
		}
	}
	return ""
}

// waitDeadlineClear polls the record until no request deadline lies within a look of step, and
// fails by name, with the deadline, when ctx ends first: the bound is ctx's.
func waitDeadlineClear(
	ctx context.Context, poll time.Duration, trace func() []string, now func() time.Duration,
	step time.Duration,
) error {
	for {
		due := deadlineAhead(trace(), now(), step)
		if due == "" {
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("a look of %v would fire the request deadline due %s, and that request "+
				"did not finish within the bound: %w", step, due, ctx.Err())
		case <-time.After(poll):
		}
	}
}

// driveLooks moves the clock on n looks of step, the one place a test does so in steps: before each
// look it waits for the verdict loop's timer, calls between (when set) with the look's number,
// then waits until no request deadline lies within the look, and only then advances. A request
// that does not finish inside the world's clock-wait bound fails the test by name.
func (w *world) driveLooks(t *testing.T, step time.Duration, n int, between func(look int)) {
	t.Helper()
	for look := range n {
		w.awaitDue(step, "verdicts")
		if between != nil {
			between(look)
		}
		ctx, cancel := context.WithTimeout(context.Background(), clockWaitBound)
		err := waitDeadlineClear(
			ctx, announcePoll, func() []string { return w.clk.Trace(256) }, w.clk.Mono, step)
		cancel()
		if err != nil {
			check(t, fmt.Errorf("look %d: %w; %s;\nthe fake's own record, last 40, oldest first:\n  %s",
				look, err, sessionEnd(w.verdictTeam), strings.Join(w.clk.Trace(40), "\n  ")))
		}
		w.clk.Advance(step)
	}
}

func TestALookNamesTheRequestDeadlineItWouldFire(t *testing.T) {
	const (
		syncArmed  = "armed due 1h0m55s (in 45s) at client.go:425, the fake at 1h0m10s"
		verdictOne = "armed due 1h0m55s (in 5s) at verdicts.go:60, the fake at 1h0m50s"
		late       = 1*time.Hour + 50*time.Second
		early      = 1*time.Hour + 45*time.Second
		sameDue    = 1*time.Hour + 55*time.Second
	)
	cases := []struct {
		name  string
		trace []string
		now   time.Duration
		want  string
	}{
		{"a sync in flight whose limit the look reaches", []string{syncArmed}, late, "1h0m55s"},
		{"a sync in flight whose limit the look does not reach", []string{syncArmed}, early, ""},
		{
			"a request that finished before the look",
			[]string{syncArmed, "cancelled due 1h0m55s, the fake at 1h0m52s"},
			late, "",
		},
		{
			"a deadline that already fired",
			[]string{syncArmed, "fired due 1h0m55s, the fake at 1h0m55s"},
			late, "",
		},
		{"a timer of the verdict loop is not a request deadline", []string{verdictOne}, late, ""},
		{
			// The record says only which due time fired, never which timer: when two are armed at
			// one due and one line fires it, the deadline is named, since a hidden deadline is the
			// defect and a needless wait is harmless.
			"a verdict timer and a sync deadline share a due and one fire is recorded",
			[]string{syncArmed, verdictOne, "fired due 1h0m55s, the fake at 1h0m55s"},
			sameDue, "1h0m55s",
		},
		{
			// The same direction for a cancel: one cancel of two timers at one due.
			"a verdict timer and a sync deadline share a due and one cancel is recorded",
			[]string{syncArmed, verdictOne, "cancelled due 1h0m55s, the fake at 1h0m52s"},
			sameDue, "1h0m55s",
		},
		{
			// A shared due is named only when the look reaches it.
			"a verdict timer and a sync deadline share a due the look does not reach",
			[]string{syncArmed, verdictOne, "fired due 1h0m55s, the fake at 1h0m55s"},
			early, "",
		},
		{
			"both timers at a shared due ended",
			[]string{
				syncArmed, verdictOne,
				"fired due 1h0m55s, the fake at 1h0m55s", "cancelled due 1h0m55s, the fake at 1h0m55s",
			},
			sameDue, "",
		},
	}
	for _, c := range cases {
		if got := deadlineAhead(c.trace, c.now, 5*time.Second); got != c.want {
			t.Errorf("%s: the deadline named is %q, want %q", c.name, got, c.want)
		}
	}
}

func TestTheWaitForADeadlineEndsWhenTheRequestFinishesAndNamesItWhenItDoesNot(t *testing.T) {
	const armed = "armed due 1h0m55s (in 45s) at client.go:425, the fake at 1h0m10s"
	now := func() time.Duration { return time.Hour + 50*time.Second }

	polls := 0
	finishes := func() []string {
		polls++
		if polls < 3 {
			return []string{armed}
		}
		return []string{armed, "cancelled due 1h0m55s, the fake at 1h0m52s"}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := waitDeadlineClear(ctx, time.Millisecond, finishes, now, 5*time.Second); err != nil {
		t.Errorf("a request that finished after two polls gave %v, want none", err)
	}
	if polls != 3 {
		t.Errorf("the wait polled %d times, want 3", polls)
	}

	never := func() []string { return []string{armed} }
	short, stop := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer stop()
	err := waitDeadlineClear(short, time.Millisecond, never, now, 5*time.Second)
	if err == nil || !strings.Contains(err.Error(), "1h0m55s") ||
		!strings.Contains(err.Error(), "did not finish within the bound") {
		t.Errorf("a request that never finished gave %v, want an error naming its due and the bound", err)
	}
}
