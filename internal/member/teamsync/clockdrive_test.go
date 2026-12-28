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
// the last 256 events, so a deadline armed before that window is not seen. A record the parser
// refuses (a line of the form before the site was printed, or of no known form) is an error, not
// a record without a deadline.
func deadlineAhead(trace []string, now, d time.Duration) (string, error) {
	events, err := parseTrace(trace)
	if err != nil {
		return "", err
	}
	byDue := map[string]*dueTimers{}
	var order []string
	slot := func(due string) *dueTimers {
		if byDue[due] == nil {
			byDue[due] = &dueTimers{}
			order = append(order, due)
		}
		return byDue[due]
	}
	for _, ev := range events {
		switch ev.Kind {
		case kindArmed:
			s := slot(ev.Due)
			s.armed++
			s.request = s.request || strings.HasPrefix(ev.Site, "client.go:")
		case kindFired, kindCancelled:
			slot(ev.Due).ended++
		}
	}
	for _, due := range order {
		s := byDue[due]
		if !s.request || s.ended >= s.armed {
			continue
		}
		if at, perr := time.ParseDuration(due); perr == nil && at > now+d {
			continue
		}
		return due, nil
	}
	return "", nil
}

// driveLooks moves the clock on n looks of step, the one place a test does so in steps: before each
// look it waits for the verdict loop's timer, calls between (when set) with the look's number,
// then waits until no request deadline lies within the look, and only then advances. A request
// that does not finish inside the world's clock-wait bound fails the test by name.
func (w *world) driveLooks(t *testing.T, step time.Duration, n int, between func(look int)) {
	t.Helper()
	check(t, stepRefused(step))
	for look := range n {
		w.awaitDue(step, "verdicts")
		if between != nil {
			between(look)
		}
		ctx, cancel := context.WithTimeout(context.Background(), clockWaitBound)
		err := waitRequestsClear(
			ctx, announcePoll, func() []string { return w.clk.Trace(256) }, w.clk.Mono,
			w.srv.InFlight, step)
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
			[]string{syncArmed, "cancelled due 1h0m55s (armed at client.go:425), the fake at 1h0m52s"},
			late, "",
		},
		{
			"a deadline that already fired",
			[]string{syncArmed, "fired due 1h0m55s (armed at client.go:425), the fake at 1h0m55s"},
			late, "",
		},
		{"a timer of the verdict loop is not a request deadline", []string{verdictOne}, late, ""},
		{
			// The record says only which due time fired, never which timer: when two are armed at
			// one due and one line fires it, the deadline is named, since a hidden deadline is the
			// defect and a needless wait is harmless.
			"a verdict timer and a sync deadline share a due and one fire is recorded",
			[]string{syncArmed, verdictOne, "fired due 1h0m55s (armed at client.go:425), the fake at 1h0m55s"},
			sameDue, "1h0m55s",
		},
		{
			// The same direction for a cancel: one cancel of two timers at one due.
			"a verdict timer and a sync deadline share a due and one cancel is recorded",
			[]string{syncArmed, verdictOne, "cancelled due 1h0m55s (armed at client.go:425), the fake at 1h0m52s"},
			sameDue, "1h0m55s",
		},
		{
			// A shared due is named only when the look reaches it.
			"a verdict timer and a sync deadline share a due the look does not reach",
			[]string{syncArmed, verdictOne, "fired due 1h0m55s (armed at client.go:425), the fake at 1h0m55s"},
			early, "",
		},
		{
			"both timers at a shared due ended",
			[]string{
				syncArmed, verdictOne,
				"fired due 1h0m55s (armed at client.go:425), the fake at 1h0m55s",
				"cancelled due 1h0m55s (armed at verdicts.go:60), the fake at 1h0m55s",
			},
			sameDue, "",
		},
	}
	for _, c := range cases {
		got, err := deadlineAhead(c.trace, c.now, 5*time.Second)
		if err != nil {
			t.Errorf("%s: the record was refused: %v", c.name, err)
		}
		if got != c.want {
			t.Errorf("%s: the deadline named is %q, want %q", c.name, got, c.want)
		}
	}
}

// shortestRequestLimit is the shortest limit the client arms on a request in these worlds (the
// per-try limit, 15 s in the fake's record); a look not shorter than it could pass the limit of a
// request that starts after the count was read.
const shortestRequestLimit = 15 * time.Second

// stepRefused is an error, naming the step and the limit, when a look of step is not shorter than
// shortestRequestLimit.
func stepRefused(step time.Duration) error {
	if step < shortestRequestLimit {
		return nil
	}
	return fmt.Errorf("a look of %v is not shorter than the shortest request limit %v, so a request "+
		"that starts after the count was read could be passed by it", step, shortestRequestLimit)
}

// waitRequestsClear is nil at once when no request is in flight, whatever the record shows, or
// when no request deadline lies within a look of step; else it polls until one of those holds, and
// fails by name, with the count, the deadline and ctx's error, when ctx ends first: the bound is
// ctx's. The count is the fact; the record only says whether a deadline is in reach.
func waitRequestsClear(
	ctx context.Context, poll time.Duration, trace func() []string, now func() time.Duration,
	inFlight func() int, step time.Duration,
) error {
	for {
		n := inFlight()
		if n == 0 {
			return nil
		}
		due, err := deadlineAhead(trace(), now(), step)
		if err != nil {
			return fmt.Errorf("the record of the fake clock cannot be read, with %d request(s) in flight: %w", n, err)
		}
		if due == "" {
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("a look of %v would fire the request deadline due %s with %d request(s) "+
				"in flight, and they did not finish within the bound: %w", step, due, n, ctx.Err())
		case <-time.After(poll):
		}
	}
}

const (
	heldSync  = "armed due 1h0m55s (in 45s) at client.go:425, the fake at 1h0m10s"
	heldNow   = time.Hour + 50*time.Second
	heldLook  = 5 * time.Second
	heldBound = 20 * time.Millisecond
)

// A request in flight with a deadline in reach is waited for, and the wait that ran out names the
// count, the deadline and the bound.
func TestAHeldRequestWithItsDeadlineInReachFailsTheWaitByName(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), heldBound)
	defer cancel()
	record := func() []string { return []string{heldSync} }
	now := func() time.Duration { return heldNow }
	held := func() int { return 1 }
	err := waitRequestsClear(ctx, time.Millisecond, record, now, held, heldLook)
	if err == nil {
		t.Fatal("a held request with its deadline in reach gave no failure")
	}
	for _, want := range []string{"1 request", "1h0m55s", "bound"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the failure does not say %q: %v", want, err)
		}
	}
}

// With no request in flight there is no wait, whatever the record shows: a timer of the verdict
// loop and an earlier request's limit at one due is no hazard.
func TestNothingInFlightMeansNoWait(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), heldBound)
	defer cancel()
	shared := "armed due 1h0m55s (in 5s) at verdicts.go:60, the fake at 1h0m50s"
	record := func() []string {
		return []string{heldSync, shared, "cancelled due 1h0m55s (armed at verdicts.go:60), the fake at 1h0m52s"}
	}
	now := func() time.Duration { return heldNow }
	none := func() int { return 0 }
	if err := waitRequestsClear(ctx, time.Millisecond, record, now, none, heldLook); err != nil {
		t.Errorf("with nothing in flight the wait gave %v, want none", err)
	}
}

// A request in flight whose deadline lies beyond a look is no wait: nothing the look does can reach
// it, so the look goes at once.
func TestARequestInFlightWithNoDeadlineInReachIsNoWait(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), heldBound)
	defer cancel()
	record := func() []string { return []string{heldSync} }
	early := func() time.Duration { return time.Hour + 10*time.Second }
	held := func() int { return 1 }
	if err := waitRequestsClear(ctx, time.Millisecond, record, early, held, heldLook); err != nil {
		t.Errorf("a request whose deadline is 45 s away gave %v, want none", err)
	}
}

// A request that finishes during the wait ends it before the bound, which is what makes it a wait
// and not a sleep.
func TestARequestThatFinishesDuringTheWaitEndsItEarly(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	record := func() []string { return []string{heldSync} }
	now := func() time.Duration { return heldNow }
	polls := 0
	count := func() int {
		polls++
		if polls < 3 {
			return 1
		}
		return 0
	}
	if err := waitRequestsClear(ctx, time.Millisecond, record, now, count, heldLook); err != nil {
		t.Errorf("a request that finished after two polls gave %v, want none", err)
	}
	if polls != 3 {
		t.Errorf("the wait polled the count %d times, want 3", polls)
	}
}

// A look that is not shorter than the shortest limit is refused by name, because a request that
// starts after the count was read could then be passed by the one step.
func TestALookNotShorterThanTheShortestLimitIsRefused(t *testing.T) {
	if err := stepRefused(heldLook); err != nil {
		t.Errorf("a look of %v was refused: %v", heldLook, err)
	}
	for _, step := range []time.Duration{shortestRequestLimit, 10 * time.Minute} {
		err := stepRefused(step)
		if err == nil || !strings.Contains(err.Error(), step.String()) ||
			!strings.Contains(err.Error(), shortestRequestLimit.String()) {
			t.Errorf("a look of %v gave %v, want a refusal naming it and the limit", step, err)
		}
	}
}
