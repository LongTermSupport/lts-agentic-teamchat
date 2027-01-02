package teamsync

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-go-kit/testkit/leakcheck"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/matrix/fakehs"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/testwait"
)

// Plan 00035 Task 3.1: the looks of a test move the fake clock, and a request of the team's
// session that is in flight has a limit on that same clock. A look that carries the clock past the
// limit of a request still in flight ends the session with the request's own timeout, which the
// code is right to do; the defect is the driver, which had no rule against it. The driver's rule
// is these functions: before a look of d from now, name the request deadline the look would fire,
// and wait for that request to finish, inside a bound, or fail by name.

// siteDue names a timer by the site that armed it and its due time: two timers of one site and due
// are told from a timer of another site at the same due.
type siteDue struct{ site, due string }

// deadlineAhead is the due time of a request deadline of the client (a timer armed at client.go)
// that is still armed in the fake's record and that a look of d from now, the fake standing at
// now, would fire; "" when there is none. Timers are counted per arming site and due as armed
// minus ended, so the verdict loop's timer, armed at another site, is never a request deadline
// though it shares a due. A due the record gives in a form that is no duration is named, for the
// hazard of a hidden deadline. The fake keeps the last 256 events: a fire or a cancel whose arm is
// not in the record is an error naming the line, never counted as zero, and so is a record the
// parser refuses (a line of the form before the site was printed, or of no known form).
func deadlineAhead(trace []string, now, d time.Duration) (string, error) {
	armed, err := armedTimers(trace)
	if err != nil {
		return "", err
	}
	for _, key := range armed {
		if !strings.HasPrefix(key.site, "client.go:") {
			continue
		}
		if at, perr := time.ParseDuration(key.due); perr == nil && at > now+d {
			continue
		}
		return key.due, nil
	}
	return "", nil
}

// syncDeadlineAhead is deadlineAhead for the deadline of a sync alone, the one request armed for
// requestDeadline: a member has one in flight at a time.
func syncDeadlineAhead(trace []string, now, d time.Duration) (string, error) {
	events, err := parseTrace(trace)
	if err != nil {
		return "", err
	}
	syncs := map[siteDue]bool{}
	for _, ev := range events {
		if ev.Kind == kindArmed && ev.Span == requestDeadline.String() {
			syncs[siteDue{ev.Site, ev.Due}] = true
		}
	}
	armed, err := armedTimers(trace)
	if err != nil {
		return "", err
	}
	for _, key := range armed {
		if !syncs[key] || !strings.HasPrefix(key.site, "client.go:") {
			continue
		}
		at, perr := time.ParseDuration(key.due)
		if perr != nil {
			return "", fmt.Errorf("the sync deadline is due %q, which is no duration: %w", key.due, perr)
		}
		if at <= now+d {
			return key.due, nil
		}
	}
	return "", nil
}

// armedTimers are the timers the record shows armed and not yet fired or cancelled, in the order
// they were first armed, by arming site and due. A fire or a cancel whose arm is not in the record
// is an error naming the line, and so is a record the parser refuses.
func armedTimers(trace []string) ([]siteDue, error) {
	events, err := parseTrace(trace)
	if err != nil {
		return nil, err
	}
	outstanding := map[siteDue]int{}
	var order []siteDue
	for _, ev := range events {
		key := siteDue{ev.Site, ev.Due}
		switch ev.Kind {
		case kindArmed:
			if _, seen := outstanding[key]; !seen {
				order = append(order, key)
			}
			outstanding[key]++
		case kindFired, kindCancelled:
			if outstanding[key] == 0 {
				return nil, fmt.Errorf("the record line %q ends a timer whose arm is not in the record "+
					"(the fake keeps the last %d events, so the arm may have fallen out of them)", ev.Line, traceRing)
			}
			outstanding[key]--
		}
	}
	var armed []siteDue
	for _, key := range order {
		if outstanding[key] > 0 {
			armed = append(armed, key)
		}
	}
	return armed, nil
}

// pendingEvents are the armed timers that a look must fire before the member can send its next
// sync, named by site and due: every armed timer due no later than horizon from now, but the
// verdict loop's own, which the very look re-arms (it is due within every horizon at every look,
// so counting it would make a look always pending). A timer due later than the horizon cannot move
// the member's next sync by arithmetic and is not named. A due the record gives in a form that is
// no duration is an error naming the line, never taken as far off.
func pendingEvents(trace []string, now, horizon time.Duration) ([]string, error) {
	armed, err := armedTimers(trace)
	if err != nil {
		return nil, err
	}
	var pending []string
	for _, key := range armed {
		if strings.HasPrefix(key.site, "verdicts.go:") {
			continue
		}
		at, perr := time.ParseDuration(key.due)
		if perr != nil {
			return nil, fmt.Errorf("the timer armed at %s is due %q, which is no duration: %w",
				key.site, key.due, perr)
		}
		if at > now+horizon {
			continue
		}
		pending = append(pending, key.site+" due "+key.due)
	}
	return pending, nil
}

// driveLooks moves the clock on n looks of step, the one place a test does so in steps: before each
// look it waits for the verdict loop's timer, calls between (when set) with the look's number,
// then waits until the homeserver holds the member's sync (unless the test keeps it away, with
// syncAway) and no request deadline lies within the look, and only then advances. A wait that
// does not end inside the world's clock-wait bound fails the test by name.
func (w *world) driveLooks(t *testing.T, step time.Duration, n int, between func(look int)) {
	t.Helper()
	trace := func() []string { return w.clk.Trace(256) }
	for look := range n {
		w.awaitDue(step, "verdicts")
		if between != nil {
			between(look)
		}
		ctx, cancel := context.WithTimeout(context.Background(), clockWaitBound)
		var err error
		if !w.syncAway {
			err = waitSyncHeld(ctx, announcePoll, trace)
		}
		if err == nil {
			err = waitRequestsClear(ctx, announcePoll, trace, w.clk.Mono, step, func() string {
				return requestsReceived(w.srv.Requests(), receivedNamed) + "; " +
					inFlightNamed(w.srv.InFlight())
			})
		}
		cancel()
		if err != nil {
			check(t, errors.New(w.lookFailure(look, err)))
		}
		w.clk.Advance(step)
	}
}

// advanceClear moves the clock on by step once no request deadline lies within it, so the move
// ends no request in flight. It is the step a loop of a test takes. A wait that does not end
// inside the world's clock-wait bound fails the test by name.
func (w *world) advanceClear(step time.Duration) {
	w.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), clockWaitBound)
	defer cancel()
	trace := func() []string { return withoutOrphanEnds(w.clk.Trace(256)) }
	if !w.syncAway {
		check(w.t, waitSyncUnheldOver(ctx, announcePoll, trace))
	}
	check(w.t, waitRequestsClear(ctx, announcePoll, trace, w.clk.Mono, step, func() string {
		return requestsReceived(w.srv.Requests(), receivedNamed) + "; " + inFlightNamed(w.srv.InFlight())
	}))
	w.clk.Advance(step)
}

// withoutOrphanEnds is the record without the fires and cancels whose arm is not in it: the arm
// of such a timer fell out of the fake's ring, and the timer has ended, so it is no deadline. It
// is for advanceClear alone, which never moves the clock while a request deadline is within its
// step, so the record cannot roll past the arm of a request still in flight by its own steps. A
// line that is no record line is kept, for the reader of the record to refuse by name.
func withoutOrphanEnds(lines []string) []string {
	outstanding := map[siteDue]int{}
	kept := make([]string, 0, len(lines))
	for _, line := range lines {
		events, err := parseTrace([]string{line})
		if err == nil && len(events) == 1 {
			key := siteDue{events[0].Site, events[0].Due}
			switch events[0].Kind {
			case kindArmed:
				outstanding[key]++
			case kindFired, kindCancelled:
				if outstanding[key] == 0 {
					continue
				}
				outstanding[key]--
			}
		}
		kept = append(kept, line)
	}
	return kept
}

func TestARecordsOrphanEndsAreLeftOutAndNothingElse(t *testing.T) {
	const (
		orphan = "cancelled due 1h0m15s (armed at client.go:425), the fake at 1h0m0s"
		armed  = "armed due 1h0m20s (in 20s) at client.go:425, the fake at 1h0m0s"
		ended  = "cancelled due 1h0m20s (armed at client.go:425), the fake at 1h0m0s"
		other  = "not a record line"
	)
	got := withoutOrphanEnds([]string{orphan, armed, ended, ended, other, armed})
	if want := []string{armed, ended, other, armed}; !slices.Equal(got, want) {
		t.Fatalf("kept %q, want %q", got, want)
	}
}

// unpolledLimit is the longest limit of a member's request that holds no poll: a sync's limit is
// its poll and the client's grace, so it is longer.
const unpolledLimit = 15 * time.Second

// waitSyncUnheldOver is nil once no request that holds a poll is in flight without the fake
// homeserver holding one: such a sync is sent and not yet held, its client's limit is running,
// and a step taken then leaves the hold ending no sooner than that limit, which no later wait
// mends. A record with no sync in flight passes at once. It fails by name when ctx ends first, or
// when the record cannot be read.
func waitSyncUnheldOver(ctx context.Context, poll time.Duration, trace func() []string) error {
	for {
		lines := trace()
		due, err := polledRequestArmed(lines)
		if err != nil {
			return fmt.Errorf("the record of the fake clock cannot be read: %w", err)
		}
		armed, err := armedTimers(lines)
		if err != nil {
			return fmt.Errorf("the record of the fake clock cannot be read: %w", err)
		}
		if due == "" || slices.ContainsFunc(armed, func(k siteDue) bool { return strings.HasPrefix(k.site, holdSite) }) {
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("the homeserver does not hold the sync in flight, due %s, within the bound: %w", due, ctx.Err())
		case <-time.After(poll):
		}
	}
}

// polledRequestArmed is the due of a request limit still armed that is longer than unpolledLimit,
// or empty when there is none.
func polledRequestArmed(lines []string) (string, error) {
	events, err := parseTrace(lines)
	if err != nil {
		return "", err
	}
	polled := map[siteDue]bool{}
	for _, ev := range events {
		if ev.Kind != kindArmed || !strings.HasPrefix(ev.Site, "client.go:") {
			continue
		}
		span, err := time.ParseDuration(ev.Span)
		if err != nil {
			return "", fmt.Errorf("the record line %q arms for %q, which is no duration: %w", ev.Line, ev.Span, err)
		}
		if span > unpolledLimit {
			polled[siteDue{ev.Site, ev.Due}] = true
		}
	}
	armed, err := armedTimers(lines)
	if err != nil {
		return "", err
	}
	for _, key := range armed {
		if polled[key] {
			return key.due, nil
		}
	}
	return "", nil
}

func TestAStepWaitsForASyncInFlightToBeHeld(t *testing.T) {
	const (
		sent = "armed due 1h0m55s (in 45s) at client.go:425, the fake at 1h0m10s"
		held = "armed due 1h0m40s (in 30s) at sync.go:104, the fake at 1h0m10s"
	)
	// A sync of a short poll has a shorter limit: the poll and the client's grace.
	const short = "armed due 1h0m30s (in 20s) at client.go:425, the fake at 1h0m10s"
	for name, records := range map[string][][]string{
		"no sync in flight":              {nil},
		"a sync already held":            {{sent, held}},
		"a sync held after two looks":    {{sent}, {sent}, {sent, held}},
		"a short poll's sync held later": {{short}, {short, held}},
		"a request that holds no poll":   {{"armed due 1h0m25s (in 15s) at client.go:425, the fake at 1h0m10s"}},
	} {
		polls := 0
		trace := func() []string {
			polls++
			return records[min(polls, len(records))-1]
		}
		if err := waitSyncUnheldOver(t.Context(), time.Millisecond, trace); err != nil || polls != len(records) {
			t.Errorf("%s: %d reads and %v, want %d and none", name, polls, err, len(records))
		}
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	err := waitSyncUnheldOver(ctx, time.Millisecond, func() []string { return []string{sent} })
	if !errors.Is(err, context.DeadlineExceeded) || !strings.Contains(err.Error(), "1h0m55s") {
		t.Errorf("a sync never held gave %v, want the bound and its deadline", err)
	}
}

// holdSite is the arming site of the fake homeserver's hold of a long poll (fakehs/sync.go).
const holdSite = "sync.go:"

// waitSyncHeld is nil once the record shows the fake homeserver holding a sync. The hold starts
// when the sync arrives and the client's limit when it is sent, so a look taken before the hold is
// armed can leave the hold ending no sooner than the limit. It fails by name when ctx ends first,
// or when the record cannot be read.
func waitSyncHeld(ctx context.Context, poll time.Duration, trace func() []string) error {
	for {
		armed, err := armedTimers(trace())
		if err != nil {
			return fmt.Errorf("the record of the fake clock cannot be read: %w", err)
		}
		held := func(k siteDue) bool { return strings.HasPrefix(k.site, holdSite) }
		if slices.ContainsFunc(armed, held) {
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("the homeserver holds no sync of the member within the bound: %w", ctx.Err())
		case <-time.After(poll):
		}
	}
}

// lookFailure is the text a look whose wait ran out is reported with.
func (w *world) lookFailure(look int, err error) string {
	return fmt.Sprintf("look %d: %v; %s;\nthe fake's own record, last 40, oldest first:\n  %s\n%s",
		look, err, sessionEnd(w.verdictTeam), strings.Join(w.clk.Trace(40), "\n  "),
		goroutineListing(goroutineListingCap))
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
			// The end names its arming site: the sync's fire ends the sync, and the verdict loop's
			// timer left at the due is no request deadline.
			"a verdict timer and a sync deadline share a due and the sync's fire is recorded",
			[]string{syncArmed, verdictOne, "fired due 1h0m55s (armed at client.go:425), the fake at 1h0m55s"},
			sameDue, "",
		},
		{
			"a verdict timer and a sync deadline share a due and the sync's cancel is recorded",
			[]string{syncArmed, verdictOne, "cancelled due 1h0m55s (armed at client.go:425), the fake at 1h0m52s"},
			sameDue, "",
		},
		{
			"a verdict timer's end at a shared due leaves the sync deadline",
			[]string{syncArmed, verdictOne, "cancelled due 1h0m55s (armed at verdicts.go:60), the fake at 1h0m52s"},
			sameDue, "1h0m55s",
		},
		{
			"two syncs at one due and one end leave one",
			[]string{syncArmed, syncArmed, "cancelled due 1h0m55s (armed at client.go:425), the fake at 1h0m52s"},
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

// waitRequestsClear is nil when no request deadline lies within a look of step, as the record of
// the fake shows it; else it polls the record until none does, and fails by name, with the
// deadline and ctx's error, when ctx ends first: the bound is ctx's. A record that cannot be read
// is a failure by name.
func waitRequestsClear(
	ctx context.Context, poll time.Duration, trace func() []string, now func() time.Duration,
	step time.Duration, named func() string,
) error {
	for {
		due, err := deadlineAhead(trace(), now(), step)
		if err != nil {
			return fmt.Errorf("the record of the fake clock cannot be read: %w", err)
		}
		if due == "" {
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("a look of %v would fire the request deadline due %s, and the request "+
				"did not finish within the bound: %w; %s", step, due, ctx.Err(), named())
		case <-time.After(poll):
		}
	}
}

// receivedNamed is how many of the requests received a failure names, the last of them.
const receivedNamed = 12

// requestsReceived is the text that names the last n of the requests the fake server received,
// oldest first, with the count of all of them. The fake keeps no mark of an answer, so the list is
// what arrived and not what is in flight, and the text says so: its last line is not the stuck
// request.
func requestsReceived(reqs []fakehs.Request, n int) string {
	shown := reqs
	if len(shown) > n {
		shown = shown[len(shown)-n:]
	}
	var b strings.Builder
	fmt.Fprintf(&b, "the fake server's requests: %d received, answered or not (this lists what "+
		"arrived, not what is in flight; the last %d, oldest first):", len(reqs), len(shown))
	for _, r := range shown {
		fmt.Fprintf(&b, "\n  %s %s", r.Method, r.Path)
	}
	return b.String()
}

// inFlightNamed is the text that names the requests the fake server has received and not
// answered, oldest first, with their count. In flight means received and not answered, which
// includes one held at a gate or by a fault; it does not say why a request has not been answered.
func inFlightNamed(reqs []fakehs.Request) string {
	if len(reqs) == 0 {
		return "none in flight (in flight: received and not answered)"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%d in flight (received and not answered), oldest first:", len(reqs))
	for _, r := range reqs {
		fmt.Fprintf(&b, "\n  %s %s", r.Method, r.Path)
	}
	return b.String()
}

// noRequestsNamed is the naming of a test whose failure text is not about the requests received.
func noRequestsNamed() string { return "" }

const (
	heldSync  = "armed due 1h0m55s (in 45s) at client.go:425, the fake at 1h0m10s"
	heldNow   = time.Hour + 50*time.Second
	heldLook  = 5 * time.Second
	heldBound = 20 * time.Millisecond
)

// A request with a deadline in reach is waited for, and the wait that ran out names the deadline
// and the bound.
func TestAHeldRequestWithItsDeadlineInReachFailsTheWaitByName(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), heldBound)
	defer cancel()
	record := func() []string { return []string{heldSync} }
	now := func() time.Duration { return heldNow }
	named := func() string {
		return requestsReceived([]fakehs.Request{{Method: "POST", Path: "/join/room"}}, 12)
	}
	err := waitRequestsClear(ctx, time.Millisecond, record, now, heldLook, named)
	if err == nil {
		t.Fatal("a held request with its deadline in reach gave no failure")
	}
	for _, want := range []string{
		"1h0m55s", "bound", "1 received, answered or not", "POST /join/room",
	} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the failure does not say %q: %v", want, err)
		}
	}
}

// The requests the fake server received are named in the order they came, with their count, and
// only the last of them when there are more than the limit; the fake keeps no mark of an answer,
// so the text says "received, answered or not" and does not say which is in flight.
func TestTheRequestsReceivedAreNamedInOrderWithTheirCount(t *testing.T) {
	reqs := []fakehs.Request{
		{Method: "POST", Path: "/_matrix/client/v3/join/!room:host.example"},
		{Method: "GET", Path: "/_matrix/client/v3/sync"},
		{Method: "PUT", Path: "/_matrix/client/v3/rooms/!room:host.example/send/m.room.message/t1"},
	}
	got := requestsReceived(reqs, 12)
	for _, want := range []string{
		"3 received, answered or not",
		"POST /_matrix/client/v3/join/!room:host.example",
		"GET /_matrix/client/v3/sync",
		"PUT /_matrix/client/v3/rooms/!room:host.example/send/m.room.message/t1",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the text does not say %q:\n%s", want, got)
		}
	}
	if strings.Index(got, "POST ") > strings.Index(got, "PUT ") {
		t.Errorf("the requests are not in the order received:\n%s", got)
	}
}

func TestOnlyTheLastRequestsReceivedAreNamedWhenThereAreMore(t *testing.T) {
	var reqs []fakehs.Request
	reqs = append(reqs, fakehs.Request{Method: "GET", Path: "/the-first-one"})
	for range 5 {
		reqs = append(reqs, fakehs.Request{Method: "GET", Path: "/a-later-one"})
	}
	got := requestsReceived(reqs, 5)
	if !strings.Contains(got, "6 received, answered or not") {
		t.Errorf("the text does not give the count of all 6:\n%s", got)
	}
	if !strings.Contains(got, "the last 5, oldest first") {
		t.Errorf("the text does not say it names the last 5:\n%s", got)
	}
	if strings.Contains(got, "/the-first-one") {
		t.Errorf("the text names the first of 6 requests with a limit of 5:\n%s", got)
	}
}

func TestNoRequestsReceivedIsSaidSo(t *testing.T) {
	if got := requestsReceived(nil, 12); !strings.Contains(got, "0 received") {
		t.Errorf("the text for no request does not say 0 received: %q", got)
	}
}

// A request whose deadline lies beyond a look is no wait: nothing the look does can reach it, so
// the look goes at once.
func TestARequestWithNoDeadlineInReachIsNoWait(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), heldBound)
	defer cancel()
	record := func() []string { return []string{heldSync} }
	early := func() time.Duration { return time.Hour + 10*time.Second }
	err := waitRequestsClear(ctx, time.Millisecond, record, early, heldLook, noRequestsNamed)
	if err != nil {
		t.Errorf("a request whose deadline is 45 s away gave %v, want none", err)
	}
}

// A request that finishes during the wait ends it before the bound, which is what makes it a wait
// and not a sleep.
func TestARequestThatFinishesDuringTheWaitEndsItEarly(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*testwait.Budget)
	defer cancel()
	now := func() time.Duration { return heldNow }
	polls := 0
	record := func() []string {
		polls++
		if polls < 3 {
			return []string{heldSync}
		}
		return []string{heldSync, "cancelled due 1h0m55s (armed at client.go:425), the fake at 1h0m52s"}
	}
	err := waitRequestsClear(ctx, time.Millisecond, record, now, heldLook, noRequestsNamed)
	if err != nil {
		t.Errorf("a request that finished after two polls gave %v, want none", err)
	}
	if polls != 3 {
		t.Errorf("the wait read the record %d times, want 3", polls)
	}
}

// Issue 211: another request's deadline within the look is not the held sync's.
func TestOnlyASyncsDeadlineStandsForTheHeldOne(t *testing.T) {
	other := "armed due 1h0m45s (in 15s) at client.go:425, the fake at 1h0m30s"
	held := "armed due 1h1m15s (in 45s) at client.go:425, the fake at 1h0m30s"
	for at, want := range map[time.Duration]string{
		time.Hour + 40*time.Second: "",
		time.Hour + 70*time.Second: "1h1m15s",
	} {
		got, err := syncDeadlineAhead([]string{other, held}, at, verdictLook)
		if err != nil || got != want {
			t.Errorf("at %v: %q, %v, want %q", at, got, err, want)
		}
	}
}

// A request in flight outlives the steps a test takes: the client's limit runs on the fake clock,
// so a loop that moves it while the homeserver is slow to answer would end the request (issue 223).
// The read of main's history is held here until well after the steps would have reached the limit.
func TestTheClockStepsDoNotEndARequestInFlight(t *testing.T) {
	w := newCommsWorld(t)
	w.asRoomSeat()
	w.writeMirror()
	w.readerJoinsMailIn()
	path := strings.ReplaceAll(w.main, "!", "%21") + "/messages"
	hold := make(chan struct{})
	w.srv.Inject(fakehs.Fault{Method: http.MethodGet, Path: path, Hold: hold})
	w.startTeam(w.newTeam())
	leakcheck.Poll(t, func() bool {
		return slices.ContainsFunc(w.srv.Requests(), func(r fakehs.Request) bool {
			return strings.Contains(r.Path, w.main+"/messages") || strings.Contains(r.Path, path)
		})
	})
	release := time.AfterFunc(500*time.Millisecond, func() { close(hold) })
	defer release.Stop()
	for range 4 {
		w.advanceClear(mailRecheck)
		time.Sleep(20 * time.Millisecond)
	}
	<-hold
	for _, line := range w.clk.Trace(256) {
		if strings.HasPrefix(line, "fired due ") && strings.Contains(line, "(armed at client.go:") {
			t.Fatalf("a step of the clock ended a request in flight: %s", line)
		}
	}
}
