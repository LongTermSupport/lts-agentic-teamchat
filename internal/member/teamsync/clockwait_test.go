package teamsync

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"runtime/pprof"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-go-kit/clock"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/matrix/fakehs"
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
	lines := func(int) []string { return []string{"(no trace: TEAMSYNC_CLOCK_TRACE is not set)"} }
	if os.Getenv("TEAMSYNC_CLOCK_TRACE") != "" {
		// The sampler takes the team's mutex, the one the race is read for: a repro aid only, removed with
		// the bound variable in the fix commit, and never on in a suite run.
		trace := newClockTrace(w.clk, w.verdictTeam)
		defer trace.stop()
		lines = trace.last
	}
	if err := awaitDueWithin(w.clk, clockWaitBound, d, fn); err != nil {
		msg := clockWaitFailure(err, w.clk, w.verdictTeam, d, lines(12))
		if os.Getenv("TEAMSYNC_CLOCK_DUMP") != "" {
			msg += "\n" + deadlineLines(w.clk.Trace(256)) + tailFromFirstFire(w.clk.Trace(256), 40) + requestLines(w.srv.Requests(), 12) + goroutineFrames()
		}
		check(w.t, errors.New(msg))
	}
}

// clockWaitFailure is what a failed clock wait says: the wait's own error, then the state it saw, how
// many timers the fake holds, whether one is due d from now, where the fake stands, the team's state,
// the last events of the fake's own record, and the sampled changes when the repro variable gave any.
func clockWaitFailure(err error, clk *clock.Fake, tm *Team, d time.Duration, trace []string) string {
	armed, aerr := clk.Armed(d)
	return fmt.Sprintf("%v; the world stood: %d timers armed, one due %v from now: %v (%v), the fake at %v; %s;\nthe fake's own record, last %d, oldest first:\n  %s%s",
		err, clk.Waiters(), d, armed, aerr, clk.Mono(), teamState(tm), clockRecordLines, strings.Join(clk.Trace(clockRecordLines), "\n  "), sampled(trace))
}

// deadlineLines says, for each request deadline the client armed on the fake clock (the timers armed
// at client.go), whether it fired, was cancelled by the request finishing, or is still armed, read
// from the fake's own record by its due time. The fake records the base name of the file only, so any
// file named client.go matches; the length tells a sync deadline (hold plus grace, 45s for a 30s hold)
// from another. A fate is matched by the due time alone: two timers armed with the same due time take
// the first matching line each, so the first can show the other's fate. A repro aid of Plan 00035,
// removed in the fix commit.
func deadlineLines(trace []string) string {
	var b strings.Builder
	b.WriteString("the request deadlines the client armed, and what became of each:\n")
	for i, line := range trace {
		if !strings.Contains(line, " at client.go:") {
			continue
		}
		_, afterIn, _ := strings.Cut(line, "(in ")
		span, _, _ := strings.Cut(afterIn, ")")
		_, at, _ := strings.Cut(line, "the fake at ")
		fmt.Fprintf(&b, "  deadline of %s armed at %s: %s\n", span, at, fateOf(trace[i+1:], line))
	}
	return b.String()
}

// tailFromFirstFire is the last n events of the fake's record from the moment the first 45 s request
// deadline fired, so the restart that follows (its arms, the clock's moves) reads in order. A repro aid
// of Plan 00035, removed in the fix commit.
func tailFromFirstFire(trace []string, n int) string {
	due := ""
	for _, line := range trace {
		if strings.Contains(line, " at client.go:") && strings.Contains(line, "(in 45s)") {
			due, _, _ = strings.Cut(strings.TrimPrefix(line, "armed due "), " ")
			break
		}
	}
	from := -1
	for i, line := range trace {
		if due != "" && strings.HasPrefix(line, "fired due "+due+",") {
			from = i
			break
		}
	}
	if from < 0 {
		return "no 45s deadline fired in the record\n"
	}
	events := trace[from:]
	shown := events[max(0, len(events)-n):]
	return fmt.Sprintf("the last %d of %d events from the first 45s deadline fire:\n  %s\n", len(shown), len(events), strings.Join(shown, "\n  "))
}

// runLine is one line for a run, pass or fail: what became of the first 45 s request deadline,
// and the 30 s timers the fake held, from its own record. A repro aid of Plan 00035,
// removed in the fix commit.
func runLine(name string, trace []string) string {
	const span, hold = "45s", "30s"
	ring := fmt.Sprintf("ring: %d events, oldest at %s", len(trace), oldestAt(trace))
	if len(trace) >= traceRing {
		ring = "ring full (" + ring + "): the run's start may be lost"
	}
	first := fmt.Sprintf("none in the last %d events", len(trace))
	for _, line := range strings.Split(deadlineLines(trace), "\n") {
		if strings.Contains(line, "deadline of "+span+" armed") {
			first = strings.TrimSpace(line)
			break
		}
	}
	return fmt.Sprintf("RUN %s: %s; first %s deadline: %s; timers of %s: %s", name, ring, span, first, hold, dueGroups(trace, hold))
}

// dueGroups says, for the timers of one length the record holds, one entry per due time: how many were
// armed and by which file:line, and how many of that due fired, were cancelled or are still armed.
// Timers that share a due time cannot be told apart in the record, so the entry counts them together
// and does not give the fate of one to all.
func dueGroups(trace []string, length string) string {
	var order []string
	armedBy := map[string][]string{}
	for _, line := range trace {
		if !strings.HasPrefix(line, "armed ") || !strings.Contains(line, "(in "+length+")") {
			continue
		}
		due, _, _ := strings.Cut(strings.TrimPrefix(line, "armed due "), " ")
		_, afterAt, _ := strings.Cut(line, ") at ")
		site, _, _ := strings.Cut(afterAt, ",")
		if _, seen := armedBy[due]; !seen {
			order = append(order, due)
		}
		armedBy[due] = append(armedBy[due], site)
	}
	groups := make([]string, 0, len(order))
	for _, due := range order {
		fired, cancelled := endedAt(trace, due)
		sites := armedBy[due]
		groups = append(groups, fmt.Sprintf("due %s: %d armed (%s), fired %d, cancelled %d, still armed %d",
			due, len(sites), siteCounts(sites), fired, cancelled, len(sites)-fired-cancelled))
	}
	return strings.Join(groups, " | ")
}

// endedAt counts the events of the record that say a timer of the due time fired, and those that say
// one was cancelled.
func endedAt(trace []string, due string) (fired, cancelled int) {
	for _, line := range trace {
		if strings.HasPrefix(line, "fired due "+due+",") {
			fired++
		}
		if strings.HasPrefix(line, "cancelled due "+due+",") {
			cancelled++
		}
	}
	return fired, cancelled
}

// siteCounts lists each file:line once, in order of first sight, with " xN" after one that armed more
// than one timer.
func siteCounts(sites []string) string {
	var order []string
	count := map[string]int{}
	for _, s := range sites {
		if count[s] == 0 {
			order = append(order, s)
		}
		count[s]++
	}
	for i, s := range order {
		if count[s] > 1 {
			order[i] = fmt.Sprintf("%s x%d", s, count[s])
		}
	}
	return strings.Join(order, ", ")
}

// traceRing is how many events the fake's record keeps (kit clock.Fake).
const traceRing = 256

// fateOf is what the record says became of the timer an armed line names, by its due time alone (two
// timers of one due time take the first matching line each): fired at, cancelled at, or still armed.
func fateOf(trace []string, armed string) string {
	due, _, _ := strings.Cut(strings.TrimPrefix(armed, "armed due "), " ")
	for _, line := range trace {
		if rest, ok := strings.CutPrefix(line, "fired due "+due+","); ok {
			return "fired at " + strings.TrimPrefix(rest, " the fake at ")
		}
		if rest, ok := strings.CutPrefix(line, "cancelled due "+due+","); ok {
			return "cancelled at " + strings.TrimPrefix(rest, " the fake at ")
		}
	}
	return "still armed"
}

// oldestAt is the fake time of the oldest event in a record, or "none" for an empty one.
func oldestAt(trace []string) string {
	if len(trace) == 0 {
		return "none"
	}
	_, at, _ := strings.Cut(trace[0], "the fake at ")
	return at
}

// requestLines is the last n of the requests the fake homeserver received, oldest first, as method,
// path and the names of the query keys; a header and a query value can carry a token and are never
// printed. A repro aid of Plan 00035, removed in the fix commit.
func requestLines(reqs []fakehs.Request, n int) string {
	reqs = reqs[max(0, len(reqs)-n):]
	var b strings.Builder
	b.WriteString("the last requests the fake homeserver saw, oldest first:\n")
	for _, r := range reqs {
		keys := make([]string, 0, len(r.Query))
		for k := range r.Query {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		line := r.Method + " " + r.Path
		if len(keys) > 0 {
			line += " ?" + strings.Join(keys, "&")
		}
		b.WriteString("  " + line + "\n")
	}
	return b.String()
}

// goroutineFrames is where every goroutine of the test process stands, as function names and file and
// line only (the goroutine profile at debug level 1 carries no argument values and no environment), so
// a clock wait that never ends shows what each goroutine of the code under test waits on. It is a repro
// aid of Plan 00035, printed only when TEAMSYNC_CLOCK_DUMP is set, and removed in the fix commit.
func goroutineFrames() string {
	var b strings.Builder
	if err := pprof.Lookup("goroutine").WriteTo(&b, 1); err != nil {
		return fmt.Sprintf("the goroutine profile could not be written: %v", err)
	}
	return "goroutines at the failed wait:\n" + b.String()
}

// The request record keeps the last requests' method, path and query key names, and never a header
// or a query value.
func TestTheRequestRecordNamesNoHeaderAndNoQueryValue(t *testing.T) {
	reqs := []fakehs.Request{
		{Method: "GET", Path: "/old", Query: url.Values{"k": {"v"}}},
		{Method: "GET", Path: "/_matrix/sync", Query: url.Values{"timeout": {"30000"}, "since": {"s1"}}, Header: http.Header{"Authorization": {"Bearer sekrit"}}},
		{Method: "PUT", Path: "/send", Header: http.Header{"X-Other": {"hdrval"}}},
	}
	got := requestLines(reqs, 2)
	for _, want := range []string{"GET /_matrix/sync ?since&timeout", "PUT /send"} {
		if !strings.Contains(got, want) {
			t.Errorf("the record does not say %q: %s", want, got)
		}
	}
	for _, not := range []string{"/old", "sekrit", "hdrval", "30000", "s1", "Authorization"} {
		if strings.Contains(got, not) {
			t.Errorf("the record carries %q: %s", not, got)
		}
	}
}

// The deadline record names each request deadline the client armed on the fake clock, and what became
// of it: fired, cancelled by the request finishing, or still armed.
func TestTheDeadlineRecordSaysWhatBecameOfEachRequestDeadline(t *testing.T) {
	trace := []string{
		"armed due 1h0m45s (in 45s) at client.go:425, the fake at 1h0m0s",
		"armed due 1h0m5s (in 5s) at verdicts.go:60, the fake at 1h0m0s",
		"fired due 1h0m5s, the fake at 1h0m5s",
		"armed due 1h0m20s (in 15s) at client.go:425, the fake at 1h0m5s",
		"cancelled due 1h0m20s, the fake at 1h0m6s",
		"fired due 1h0m45s, the fake at 1h0m45s",
		"armed due 1h1m10s (in 15s) at client.go:425, the fake at 1h0m55s",
	}
	got := deadlineLines(trace)
	for _, want := range []string{
		"deadline of 45s armed at 1h0m0s: fired at 1h0m45s",
		"deadline of 15s armed at 1h0m5s: cancelled at 1h0m6s",
		"deadline of 15s armed at 1h0m55s: still armed",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the record does not say %q: %s", want, got)
		}
	}
	if n := strings.Count(got, "  deadline of "); n != 3 {
		t.Errorf("the record has %d deadlines, want the 3 of the client and no other timer (the 5s one is the verdict loop's): %s", n, got)
	}
}

// The run line says, for one run pass or fail, what became of the first request deadline of a given
// length and which timers of that length the fake held, so the failures of a repeat read against the
// passes.
func TestTheRunLineSaysWhatBecameOfTheFirstDeadlineOfALength(t *testing.T) {
	trace := []string{
		"armed due 1h0m30s (in 30s) at hold.go:77, the fake at 1h0m0s",
		"armed due 1h0m45s (in 45s) at client.go:425, the fake at 1h0m0s",
		"fired due 1h0m30s, the fake at 1h0m30s",
		"cancelled due 1h0m45s, the fake at 1h0m31s",
		"armed due 1h1m30s (in 45s) at client.go:425, the fake at 1h0m45s",
	}
	got := runLine("TestX", trace)
	for _, want := range []string{
		"RUN TestX: ring: 5 events, oldest at 1h0m0s; first 45s deadline: deadline of 45s armed at 1h0m0s: cancelled at 1h0m31s",
		"timers of 30s: due 1h0m30s: 1 armed (hold.go:77), fired 1, cancelled 0, still armed 0",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the run line does not say %q: %s", want, got)
		}
	}
	if n := strings.Count(got, "still armed "); n != 1 {
		t.Errorf("the run line has %d timer groups, want the one of 30s: %s", n, got)
	}
	// Timers that share a due time are one group: the line counts how each ended and does not give the
	// fate of one to all.
	mixed := []string{
		"armed due 1h0m30s (in 30s) at hold.go:77, the fake at 1h0m0s",
		"armed due 1h0m30s (in 30s) at rooms.go:262, the fake at 1h0m0s",
		"armed due 1h0m30s (in 30s) at rooms.go:262, the fake at 1h0m0s",
		"fired due 1h0m30s, the fake at 1h0m30s",
		"cancelled due 1h0m30s, the fake at 1h0m30s",
		"cancelled due 1h0m30s, the fake at 1h0m30s",
	}
	if grouped := runLine("TestM", mixed); !strings.Contains(grouped, "due 1h0m30s: 3 armed (hold.go:77, rooms.go:262 x2), fired 1, cancelled 2, still armed 0") {
		t.Errorf("three timers of one due do not read as one group with their counts: %s", grouped)
	}
	if !strings.Contains(got, "ring: 5 events, oldest at 1h0m0s") {
		t.Errorf("the run line does not say how much of the run the record holds: %s", got)
	}
	if none := runLine("TestY", nil); !strings.Contains(none, "none in the last 0 events") {
		t.Errorf("a run with no such deadline does not say so: %s", none)
	}
	// A run that made more events than the record keeps has lost its start: the line says so and does
	// not read a missing arm as no arm.
	full := make([]string, traceRing)
	for i := range full {
		full[i] = "fired due 1h5m0s, the fake at 1h5m0s"
	}
	if rolled := runLine("TestZ", full); !strings.Contains(rolled, "ring full") || !strings.Contains(rolled, "none in the last 256 events") {
		t.Errorf("a full record is read as a run with no deadline: %s", rolled)
	}
}

// The tail says what the fake recorded from the moment the first 45 s deadline fired: the restart's
// arms and the clock's moves, in order, and nothing before it.
func TestTheTailNamesTheEventsFromTheFirstDeadlineFire(t *testing.T) {
	trace := []string{
		"armed due 1h0m30s (in 30s) at hold.go:77, the fake at 1h0m0s",
		"armed due 1h0m45s (in 45s) at client.go:425, the fake at 1h0m0s",
		"advance by 5s, the fake at 1h0m5s",
		"fired due 1h0m45s, the fake at 1h0m45s",
		"armed due 1h0m46s (in 1s) at teamsync.go:441, the fake at 1h0m45s",
		"advance by 5s, the fake at 1h0m50s",
		"fired due 1h0m46s, the fake at 1h0m50s",
	}
	got := tailFromFirstFire(trace, 3)
	for _, want := range []string{
		"the last 3 of 4 events from the first 45s deadline fire",
		"armed due 1h0m46s (in 1s) at teamsync.go:441",
		"fired due 1h0m46s, the fake at 1h0m50s",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the tail does not say %q: %s", want, got)
		}
	}
	if strings.Contains(got, "hold.go") || strings.Contains(got, "advance by 5s, the fake at 1h0m5s") {
		t.Errorf("the tail holds an event from before the fire or past its length: %s", got)
	}
	if none := tailFromFirstFire(trace[:3], 3); !strings.Contains(none, "no 45s deadline fired in the record") {
		t.Errorf("a record with no fire does not say so: %s", none)
	}
}

// The goroutine dump names the function a goroutine stands in and its file, and carries no argument
// values.
func TestTheGoroutineDumpNamesWhereGoroutinesStand(t *testing.T) {
	got := goroutineFrames()
	for _, want := range []string{"goroutines at the failed wait", "TestTheGoroutineDumpNamesWhereGoroutinesStand", "clockwait_test.go"} {
		if !strings.Contains(got, want) {
			t.Errorf("the dump does not say %q", want)
		}
	}
	if strings.Contains(got, "(0x") {
		t.Error("the dump carries argument values")
	}
}

// clockRecordLines is how many of the fake's own recorded events a failed clock wait prints.
const clockRecordLines = 40

// sampled is the sampled trace, when the repro variable asked for one, as the lines to append.
func sampled(trace []string) string {
	if len(trace) == 0 {
		return ""
	}
	return "\nsampled changes:\n  " + strings.Join(trace, "\n  ")
}

// teamState is the meta room's state and whether a loop holds a join channel, read without blocking: a
// team whose mutex another goroutine holds says so, since that is itself the state of a loop held up in
// its own handling.
func teamState(tm *Team) string {
	if tm == nil {
		return "no team under test"
	}
	if !tm.mu.TryLock() {
		return "the team's mutex is held by another goroutine, so the meta room and the join channel could not be read without blocking"
	}
	defer tm.mu.Unlock()
	if tm.meta == nil {
		return "the team has no meta room"
	}
	return fmt.Sprintf("the meta room found state %q, no loop holds a join channel: %v", tm.meta.found.state, tm.joinedWake == nil)
}

// clockTrace keeps the changes of the fake's timer count and reading, and of the team's state, seen
// from the start of a wait, so a failure shows the order of arms and moves and not only the end.
type clockTrace struct {
	mu    sync.Mutex
	lines []string
	done  chan struct{}
	ended chan struct{}
}

// newClockTrace starts sampling clk and tm until stop. The sampling is the diagnosis's, never a wait
// of the test.
func newClockTrace(clk *clock.Fake, tm *Team) *clockTrace {
	c := &clockTrace{done: make(chan struct{}), ended: make(chan struct{})}
	start := time.Now()
	go func() {
		defer close(c.ended)
		prev := ""
		for {
			cur := fmt.Sprintf("%d timers, fake at %v, %s", clk.Waiters(), clk.Mono(), teamState(tm))
			if cur != prev {
				c.mu.Lock()
				c.lines = append(c.lines, fmt.Sprintf("+%v: %s", time.Since(start).Round(time.Millisecond), cur))
				c.mu.Unlock()
				prev = cur
			}
			select {
			case <-c.done:
				return
			case <-time.After(2 * time.Millisecond):
			}
		}
	}()
	return c
}

// stop ends the sampling and waits for it to end.
func (c *clockTrace) stop() {
	close(c.done)
	<-c.ended
}

// last is the last n lines seen.
func (c *clockTrace) last(n int) []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.lines) <= n {
		return slices.Clone(c.lines)
	}
	return slices.Clone(c.lines[len(c.lines)-n:])
}

// A failed clock wait says the state it saw: the timer count, the due time, the join state, and the
// trace; a team whose mutex is held says so and is not waited for.
func TestAFailedClockWaitSaysTheStateItSaw(t *testing.T) {
	clk := clock.NewFake(time.Hour, startMS)
	err := awaitDueWithin(clk, 20*time.Millisecond, time.Second, "(*team).verdicts")
	if err == nil {
		t.Fatal("a wait for a timer nobody armed returned nil")
	}
	held := &Team{}
	held.mu.Lock()
	defer held.mu.Unlock()
	noMeta := &Team{}
	idle := &Team{meta: &sideRoom{}}
	waiting := &Team{meta: &sideRoom{}, joinedWake: make(chan struct{})}
	for name, tc := range map[string]struct {
		tm   *Team
		want []string
	}{
		"no team":       {nil, []string{"0 timers armed", "due 1s from now: false", "no team under test", "step one"}},
		"mutex held":    {held, []string{"mutex is held by another goroutine", "without blocking"}},
		"no meta room":  {noMeta, []string{"the team has no meta room"}},
		"no loop waits": {idle, []string{"no loop holds a join channel: true"}},
		"a loop waits":  {waiting, []string{"no loop holds a join channel: false"}},
	} {
		got := clockWaitFailure(err, clk, tc.tm, time.Second, []string{"step one"})
		for _, want := range tc.want {
			if !strings.Contains(got, want) {
				t.Errorf("%s: the failure %q does not say %q", name, got, want)
			}
		}
	}
}
