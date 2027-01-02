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
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-go-kit/clock"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/matrix/fakehs"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/testwait"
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
	if err := awaitDueWithin(clk, 10*testwait.Budget, time.Second, ""); err != nil {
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
		check(w.t, errors.New(w.awaitDueFailure(err, d)))
	}
}

// awaitDueFailure is the text a clock wait that ran out is reported with.
func (w *world) awaitDueFailure(err error, d time.Duration) string {
	msg := clockWaitFailure(err, w.clk, w.verdictTeam, d)
	if dumpAsked(os.LookupEnv) {
		trace := w.clk.Trace(256)
		msg += "\n" + deadlineLines(trace) + tailFromFirstFire(trace, 40) +
			requestLines(w.srv.Requests(), 12)
	}
	return msg + "\n" + goroutineListing(goroutineListingCap)
}

// goroutineListingCap is the most bytes of the goroutine listing a failure carries.
const goroutineListingCap = 16384

// goroutineListing is where every goroutine stands, in the grouped form of goroutineFrames (one
// stack for each distinct place, with its count, and no argument value), cut at limit bytes. A
// listing that was cut ends with a line that says so.
func goroutineListing(limit int) string {
	full := goroutineFrames()
	if len(full) <= limit {
		return full
	}
	return full[:limit] + fmt.Sprintf("\n[listing cut at %d bytes]", limit)
}

// clockWaitFailure is what a failed clock wait says: the wait's own error, then the state it saw,
// whether a timer is due d from now, where the fake stands, the team's state, and the last events of
// the fake's own record, which name each timer by its due time.
func clockWaitFailure(err error, clk *clock.Fake, tm *Team, d time.Duration) string {
	armed, aerr := clk.Armed(d)
	return fmt.Sprintf("%v; the world stood: one due %v from now: %v (%v), the fake at %v; %s; %s;\nthe fake's own record, last %d, oldest first:\n  %s",
		err, d, armed, aerr, clk.Mono(), teamState(tm), sessionEnd(tm), clockRecordLines, strings.Join(clk.Trace(clockRecordLines), "\n  "))
}

// sessionEnd is the last error that ended a session and its wall time, read from the health, which
// has its own lock and so is read without blocking on the team's mutex.
func sessionEnd(tm *Team) string {
	if tm == nil {
		return "the last session error: no team under test"
	}
	h := tm.healthNow()
	if h.SessionErr == "" {
		return "the last session error: none"
	}
	return fmt.Sprintf("the last session error: %q at wall %d ms", h.SessionErr, h.SessionErrAtMS)
}

// deadlineLines says, for each request deadline the client armed on the fake clock (the timers armed
// at client.go), whether it fired, was cancelled by the request finishing, or is still armed, read
// from the fake's own record by its due time. The fake records the base name of the file only, so any
// file named client.go matches; the length tells a sync deadline (hold plus grace, 45s for a 30s hold)
// from another. A fate is matched by the due time alone: two timers armed with the same due time take
// the first matching line each, so the first can show the other's fate. A repro aid of Plan 00035,
// removed in the fix commit.
func deadlineLines(trace []string) string {
	if _, err := parseTrace(trace); err != nil {
		return "the record cannot be read: " + err.Error() + "\n"
	}
	var b strings.Builder
	b.WriteString("the request deadlines the client armed, and what became of each:\n")
	for i, line := range trace {
		if !strings.HasPrefix(line, "armed due ") || !strings.Contains(line, " at client.go:") {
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
	if _, err := parseTrace(trace); err != nil {
		return "the record cannot be read: " + err.Error() + "\n"
	}
	due := ""
	for _, line := range trace {
		if strings.Contains(line, " at client.go:") && strings.Contains(line, "(in 45s)") {
			due, _, _ = strings.Cut(strings.TrimPrefix(line, "armed due "), " ")
			break
		}
	}
	from := -1
	for i, line := range trace {
		if due != "" && strings.HasPrefix(line, "fired due "+due+" (") {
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

// runRecord is what the dump prints for every run, pass or fail, once the variable is set: the run
// line, the last events of the record from the first 45 s deadline fire (at most runTailLines) and the
// session error the team held, so a pass is read beside a failure. A repro aid of Plan 00035,
// removed in the fix commit.
func runRecord(name string, trace []string, tm *Team) string {
	return runLine(name, trace) + "\n" + tailFromFirstFire(trace, runTailLines) + sessionEnd(tm) + "\n"
}

// dumpAsked says whether the dump variable is set to a value, read through lookup so a test can
// hold the check without writing the environment. Every run's record and the failed-wait dump are
// asked for by it alone. A repro aid of Plan 00035, removed in the fix commit.
func dumpAsked(lookup func(string) (string, bool)) bool {
	v, ok := lookup("TEAMSYNC_CLOCK_DUMP")
	return ok && v != ""
}

// runTailLines bounds the tail runRecord prints for a run.
const runTailLines = 40

// runLine is one line for a run, pass or fail: what became of the first 45 s request deadline,
// and the 30 s timers the fake held, from its own record. A repro aid of Plan 00035,
// removed in the fix commit.
func runLine(name string, trace []string) string {
	if _, err := parseTrace(trace); err != nil {
		return "RUN " + name + ": the record cannot be read: " + err.Error()
	}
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
		if strings.HasPrefix(line, "fired due "+due+" (") {
			fired++
		}
		if strings.HasPrefix(line, "cancelled due "+due+" (") {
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
		if _, rest, ok := strings.Cut(line, "fired due "+due+" ("); ok {
			_, at, _ := strings.Cut(rest, "the fake at ")
			return "fired at " + at
		}
		if _, rest, ok := strings.Cut(line, "cancelled due "+due+" ("); ok {
			_, at, _ := strings.Cut(rest, "the fake at ")
			return "cancelled at " + at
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
		"fired due 1h0m5s (armed at verdicts.go:60), the fake at 1h0m5s",
		"armed due 1h0m20s (in 15s) at client.go:425, the fake at 1h0m5s",
		"cancelled due 1h0m20s (armed at client.go:425), the fake at 1h0m6s",
		"fired due 1h0m45s (armed at client.go:425), the fake at 1h0m45s",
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
		"fired due 1h0m30s (armed at hold.go:77), the fake at 1h0m30s",
		"cancelled due 1h0m45s (armed at client.go:425), the fake at 1h0m31s",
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
		"fired due 1h0m30s (armed at hold.go:77), the fake at 1h0m30s",
		"cancelled due 1h0m30s (armed at rooms.go:262), the fake at 1h0m30s",
		"cancelled due 1h0m30s (armed at rooms.go:262), the fake at 1h0m30s",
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
		full[i] = "fired due 1h5m0s (armed at client.go:425), the fake at 1h5m0s"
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
		"advance by 5s from 1h0m0s",
		"fired due 1h0m45s (armed at client.go:425), the fake at 1h0m45s",
		"armed due 1h0m46s (in 1s) at teamsync.go:441, the fake at 1h0m45s",
		"advance by 5s from 1h0m45s",
		"fired due 1h0m46s (armed at teamsync.go:441), the fake at 1h0m50s",
	}
	got := tailFromFirstFire(trace, 3)
	for _, want := range []string{
		"the last 3 of 4 events from the first 45s deadline fire",
		"armed due 1h0m46s (in 1s) at teamsync.go:441",
		"fired due 1h0m46s (armed at teamsync.go:441), the fake at 1h0m50s",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the tail does not say %q: %s", want, got)
		}
	}
	if strings.Contains(got, "hold.go") || strings.Contains(got, "advance by 5s from 1h0m0s") {
		t.Errorf("the tail holds an event from before the fire or past its length: %s", got)
	}
	if none := tailFromFirstFire(trace[:3], 3); !strings.Contains(none, "no 45s deadline fired in the record") {
		t.Errorf("a record with no fire does not say so: %s", none)
	}
}

// The record of every run, pass or fail, says the run line, the last events from the first 45 s
// deadline fire, bounded, and the session error the team held at its end, so a pass can be set
// beside a failure at the same step.
func TestTheRunRecordHoldsTheRunLineTheTailAndTheSessionErrorForEveryRun(t *testing.T) {
	trace := []string{
		"armed due 1h0m45s (in 45s) at client.go:425, the fake at 1h0m0s",
		"fired due 1h0m45s (armed at client.go:425), the fake at 1h0m45s",
		"armed due 1h0m46s (in 1s) at teamsync.go:454, the fake at 1h0m45s",
		"advance by 5s from 1h0m45s",
	}
	ended := &Team{}
	ended.health.SessionErr, ended.health.SessionErrAtMS = "planted session failure", 77
	got := runRecord("TestX", trace, ended)
	for _, want := range []string{
		"RUN TestX",
		"the last 3 of 3 events from the first 45s deadline fire",
		"armed due 1h0m46s (in 1s) at teamsync.go:454",
		`the last session error: "planted session failure" at wall 77 ms`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the run record does not say %q: %s", want, got)
		}
	}
	quiet := runRecord("TestY", trace[:1], &Team{})
	for _, want := range []string{"RUN TestY", "no 45s deadline fired in the record", "the last session error: none"} {
		if !strings.Contains(quiet, want) {
			t.Errorf("the record of a quiet run does not say %q: %s", want, quiet)
		}
	}
	long := make([]string, 0, 200)
	long = append(long, trace[0], trace[1])
	for range 150 {
		long = append(long, "advance by 5s from 1h0m45s")
	}
	if lines := strings.Count(runRecord("TestZ", long, nil), "\n"); lines > 60 {
		t.Errorf("a record of %d lines is not bounded to a few dozen", lines)
	}
}

// The run record is asked for by the dump variable alone: with it unset or empty no run registers
// one, so no run prints and a suite or CI run is silent.
func TestTheRunRecordIsAskedForByTheDumpVariableAlone(t *testing.T) {
	for name, tc := range map[string]struct {
		value string
		set   bool
		want  bool
	}{
		"unset":   {"", false, false},
		"empty":   {"", true, false},
		"set":     {"1", true, true},
		"any one": {"yes", true, true},
	} {
		lookup := func(string) (string, bool) { return tc.value, tc.set }
		if got := dumpAsked(lookup); got != tc.want {
			t.Errorf("%s: dumpAsked = %v, want %v", name, got, tc.want)
		}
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

// A failed clock wait says the state it saw: whether a timer is due, the join state, and the fake's
// own record; a team whose mutex is held says so and is not waited for.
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
	ended := &Team{meta: &sideRoom{}}
	ended.health.SessionErr, ended.health.SessionErrAtMS = "planted session failure", 77
	for name, tc := range map[string]struct {
		tm   *Team
		want []string
	}{
		"no team":       {nil, []string{"the world stood: one due 1s from now: false", "no team under test"}},
		"mutex held":    {held, []string{"mutex is held by another goroutine", "without blocking"}},
		"no meta room":  {noMeta, []string{"the team has no meta room"}},
		"no loop waits": {idle, []string{"no loop holds a join channel: true"}},
		"a loop waits":  {waiting, []string{"no loop holds a join channel: false", "the last session error: none"}},
		"a session end": {ended, []string{`the last session error: "planted session failure" at wall 77 ms`}},
	} {
		got := clockWaitFailure(err, clk, tc.tm, time.Second)
		if strings.Contains(got, "timers armed") {
			t.Errorf("%s: the failure %q counts the fake's timers, which the rules refuse; the record names them by due time", name, got)
		}
		for _, want := range tc.want {
			if !strings.Contains(got, want) {
				t.Errorf("%s: the failure %q does not say %q", name, got, want)
			}
		}
	}
}
