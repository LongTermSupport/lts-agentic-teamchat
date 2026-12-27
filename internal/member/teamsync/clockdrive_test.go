package teamsync

import (
	"testing"
	"time"
)

// Plan 00035 Task 3.1: the looks of a test move the fake clock, and a request of the team's
// session that is in flight has a limit on that same clock. A look that carries the clock past the
// limit of a request still in flight ends the session with the request's own timeout, which the
// code is right to do; the defect is the driver, which has no rule against it. The driver's rule
// is this function and its test: before a look of d from now, name the request deadline the look
// would fire.

// deadlineAhead is the due time of a request deadline of the client (a timer armed at client.go)
// that is still armed in the fake's record and that a look of d from now, the fake standing at
// now, would fire; "" when there is none. It is a declared stub until the test below is red by
// its assertions.
func deadlineAhead(_ []string, _, _ time.Duration) string {
	return ""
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
	}
	for _, c := range cases {
		if got := deadlineAhead(c.trace, c.now, 5*time.Second); got != c.want {
			t.Errorf("%s: the deadline named is %q, want %q", c.name, got, c.want)
		}
	}
}
