package gather_test

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/tokenboard/gather"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

var epoch = time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)

// fakeClock advances only when slept on.
type fakeClock struct{ now time.Time }

func (c *fakeClock) Now() time.Time { return c.now }
func (c *fakeClock) Sleep(_ context.Context, d time.Duration) error {
	c.now = c.now.Add(d)
	return nil
}

// fakeBus holds each team's replies, which appear after `after` polls.
type fakeBus struct {
	replies map[string][]gather.Reply
	postErr map[string]error
	readErr map[string]error
	after   int
	polls   map[string]int
	posted  []string
}

func (b *fakeBus) Post(_ context.Context, team string) (string, error) {
	if err := b.postErr[team]; err != nil {
		return "", err
	}
	b.posted = append(b.posted, team)
	return "$req-" + team, nil
}

func (b *fakeBus) Replies(_ context.Context, team, request string) ([]gather.Reply, error) {
	if request != "$req-"+team {
		return nil, errors.New("wrong request id")
	}
	if b.polls == nil {
		b.polls = map[string]int{}
	}
	b.polls[team]++
	if err := b.readErr[team]; err != nil {
		return nil, err
	}
	if b.polls[team] <= b.after {
		return nil, nil
	}
	return b.replies[team], nil
}

type fakePresence map[string]bool

func (p fakePresence) Running(team, seat string) (bool, bool, error) {
	running, known := p[team+"/"+seat]
	return running, known, nil
}

func windows(fivePct, weeklyPct int64, resets time.Time) []proto.TokensWindow {
	return []proto.TokensWindow{
		{Window: proto.WindowFiveHour, Hundredths: fivePct * 100, ResetsAt: resets},
		{Window: proto.WindowWeekly, Hundredths: weeklyPct * 100, ResetsAt: resets.Add(72 * time.Hour)},
	}
}

func answer(read time.Time, w []proto.TokensWindow) proto.TokensAnswer {
	return proto.TokensAnswer{Windows: w, ReadMs: read.UnixMilli()}
}

func newGatherer(bus *fakeBus, p gather.Presence, log *bytes.Buffer) gather.Gatherer {
	return gather.Gatherer{
		Bus: bus, Presence: p, Clock: &fakeClock{now: epoch}, Wait: 30 * time.Second, Poll: 5 * time.Second, Log: log,
	}
}

func waited(g gather.Gatherer) time.Duration {
	return g.Clock.Now().Sub(epoch)
}

func teamA() gather.Team {
	return gather.Team{ID: "team-A", Seats: []gather.Seat{
		{Handle: "seat-A", Machine: "host-a"}, {Handle: "seat-B", Machine: "host-b"}, {Handle: "seat-C", Machine: "host-c"},
	}}
}

func run(t *testing.T, g gather.Gatherer, teams ...gather.Team) gather.Board {
	t.Helper()
	board, err := g.Gather(context.Background(), teams)
	if err != nil {
		t.Fatal(err)
	}
	return board
}

func rowOf(t *testing.T, b gather.Board, seat string) gather.Row {
	t.Helper()
	for _, r := range b.Rows {
		if r.Seat == seat {
			return r
		}
	}
	t.Fatalf("no row for %s in %+v", seat, b.Rows)
	return gather.Row{}
}

func TestEveryRosteredSeatGetsAReportedRow(t *testing.T) {
	read := epoch.Add(-time.Minute)
	w := windows(40, 10, epoch.Add(time.Hour))
	bus := &fakeBus{replies: map[string][]gather.Reply{"team-A": {
		{Sender: "seat-A", Answer: answer(read, w)}, {Sender: "seat-B", Answer: answer(read, w)}, {Sender: "seat-C", Answer: answer(read, w)},
	}}}
	board := run(t, newGatherer(bus, nil, &bytes.Buffer{}), teamA())
	if len(board.Rows) != 3 || !board.Complete() {
		t.Fatalf("rows %d complete %v", len(board.Rows), board.Complete())
	}
	r := rowOf(t, board, "seat-B")
	if r.State != gather.StateReported || r.Machine != "host-b" || r.Age != time.Minute || len(r.Windows) != 2 {
		t.Fatalf("row %+v", r)
	}
}

func TestPostsOneRequestPerTeamAndStopsWaitingWhenAllAnswered(t *testing.T) {
	w := windows(1, 2, epoch.Add(time.Hour))
	bus := &fakeBus{replies: map[string][]gather.Reply{
		"team-A": {{Sender: "seat-A", Answer: answer(epoch, w)}, {Sender: "seat-B", Answer: answer(epoch, w)}, {Sender: "seat-C", Answer: answer(epoch, w)}},
		"team-B": {{Sender: "seat-D", Answer: answer(epoch, w)}},
	}, after: 1}
	g := newGatherer(bus, nil, &bytes.Buffer{})
	run(t, g, teamA(), gather.Team{ID: "team-B", Seats: []gather.Seat{{Handle: "seat-D", Machine: "host-d"}}})
	if strings.Join(bus.posted, ",") != "team-A,team-B" {
		t.Fatalf("posted %v", bus.posted)
	}
	if waited(g) != 5*time.Second {
		t.Fatalf("waited %v; answers were there after one poll", waited(g))
	}
}

func TestSilentSeatIsNoAnswerAfterTheBoundedWait(t *testing.T) {
	w := windows(1, 2, epoch.Add(time.Hour))
	bus := &fakeBus{replies: map[string][]gather.Reply{"team-A": {{Sender: "seat-A", Answer: answer(epoch, w)}}}}
	g := newGatherer(bus, nil, &bytes.Buffer{})
	board := run(t, g, teamA())
	if rowOf(t, board, "seat-B").State != gather.StateNoAnswer || rowOf(t, board, "seat-C").State != gather.StateNoAnswer {
		t.Fatalf("rows %+v", board.Rows)
	}
	if waited(g) != 30*time.Second || board.Complete() {
		t.Fatalf("waited %v complete %v", waited(g), board.Complete())
	}
}

func TestAbsentSeatIsListedAbsentAndNotWaitedFor(t *testing.T) {
	w := windows(1, 2, epoch.Add(time.Hour))
	bus := &fakeBus{replies: map[string][]gather.Reply{"team-A": {{Sender: "seat-A", Answer: answer(epoch, w)}, {Sender: "seat-B", Answer: answer(epoch, w)}}}}
	g := newGatherer(bus, fakePresence{"team-A/seat-A": true, "team-A/seat-B": true, "team-A/seat-C": false}, &bytes.Buffer{})
	board := run(t, g, teamA())
	if rowOf(t, board, "seat-C").State != gather.StateAbsent || board.Complete() {
		t.Fatalf("rows %+v", board.Rows)
	}
	if waited(g) != 0 {
		t.Fatalf("waited %v for an absent seat", waited(g))
	}
}

func TestUnknownPresenceDropsAbsentAndShowsNoAnswerOnly(t *testing.T) {
	bus := &fakeBus{replies: map[string][]gather.Reply{}}
	for _, r := range run(t, newGatherer(bus, fakePresence{}, &bytes.Buffer{}), teamA()).Rows {
		if r.State != gather.StateNoAnswer {
			t.Fatalf("%s is %s with presence unknown", r.Seat, r.State)
		}
	}
}

func TestUnreadableAnswerCarriesItsReason(t *testing.T) {
	bus := &fakeBus{replies: map[string][]gather.Reply{"team-A": {
		{Sender: "seat-A", Answer: proto.TokensAnswer{Reason: proto.TokensNoSource, ReadMs: epoch.UnixMilli()}},
		{Sender: "seat-B", Answer: proto.TokensAnswer{Reason: proto.TokensInvalid, ReadMs: epoch.UnixMilli()}},
		{Sender: "seat-C", Answer: proto.TokensAnswer{Reason: proto.TokensStale, ReadMs: epoch.Add(-time.Hour).UnixMilli()}},
	}}}
	board := run(t, newGatherer(bus, nil, &bytes.Buffer{}), teamA())
	a, b, c := rowOf(t, board, "seat-A"), rowOf(t, board, "seat-B"), rowOf(t, board, "seat-C")
	if a.State != gather.StateUnreadable || a.Reason != proto.TokensNoSource || b.Reason != proto.TokensInvalid {
		t.Fatalf("rows %+v %+v", a, b)
	}
	if c.State != gather.StateStale || c.Reason != proto.TokensStale {
		t.Fatalf("a seat-side stale answer is stale: %+v", c)
	}
}

func TestUnexpectedSenderIsShownNotMerged(t *testing.T) {
	w := windows(90, 90, epoch.Add(time.Hour))
	bus := &fakeBus{replies: map[string][]gather.Reply{"team-A": {
		{Sender: "seat-A", Answer: answer(epoch, w)},
		{Sender: "seat-Z", Answer: answer(epoch, w)},
		{Sender: "sk-live-0123456789abcdefghijklmnop", Answer: answer(epoch, w)},
	}}}
	g := newGatherer(bus, nil, &bytes.Buffer{})
	g.Group = func(string, string) string { return "g1" }
	board := run(t, g, teamA())
	if rowOf(t, board, "seat-Z").State != gather.StateUnexpected || rowOf(t, board, "(withheld)").State != gather.StateUnexpected {
		t.Fatalf("rows %+v", board.Rows)
	}
	if len(board.Totals) != 1 || len(board.Totals[0].Seats) != 1 {
		t.Fatalf("an unexpected sender must not reach a total: %+v", board.Totals)
	}
	if board.Complete() {
		t.Fatal("an unexpected seat is an incomplete board")
	}
}

func TestUnreachableTeamIsMarkedNotSilent(t *testing.T) {
	w := windows(1, 2, epoch.Add(time.Hour))
	bus := &fakeBus{
		replies: map[string][]gather.Reply{"team-B": {{Sender: "seat-D", Answer: answer(epoch, w)}}},
		postErr: map[string]error{"team-A": errors.New("room unreachable")},
	}
	board := run(t, newGatherer(bus, nil, &bytes.Buffer{}), teamA(), gather.Team{ID: "team-B", Seats: []gather.Seat{{Handle: "seat-D", Machine: "host-d"}}})
	if len(board.Unreachable) != 1 || board.Unreachable[0] != "team-A" || board.Complete() {
		t.Fatalf("unreachable %v complete %v", board.Unreachable, board.Complete())
	}
	for _, r := range board.Rows {
		if r.Team == "team-A" && r.State != gather.StateUnreachable {
			t.Fatalf("seat of an unreachable team: %+v", r)
		}
	}
	if rowOf(t, board, "seat-D").State != gather.StateReported {
		t.Fatal("the reachable team is still gathered")
	}
}

func TestReadFailureMarksTheTeamUnreachable(t *testing.T) {
	bus := &fakeBus{readErr: map[string]error{"team-A": errors.New("sync failed")}}
	var log bytes.Buffer
	board := run(t, newGatherer(bus, nil, &log), teamA())
	if len(board.Unreachable) != 1 {
		t.Fatalf("unreachable %v", board.Unreachable)
	}
	if strings.Contains(log.String(), "sync failed") {
		t.Fatalf("an error's own text is not logged: %q", log.String())
	}
}

func TestStaleRowIsKeptVisibleAndExcludedFromTotals(t *testing.T) {
	fresh := windows(30, 5, epoch.Add(time.Hour))
	old := windows(10, 1, epoch.Add(time.Hour))
	bus := &fakeBus{replies: map[string][]gather.Reply{"team-A": {
		{Sender: "seat-A", Answer: answer(epoch.Add(-time.Minute), fresh)},
		{Sender: "seat-B", Answer: answer(epoch.Add(-time.Hour), old)},
	}}}
	g := newGatherer(bus, nil, &bytes.Buffer{})
	g.MaxAge = 15 * time.Minute
	g.Group = func(string, string) string { return "g1" }
	board := run(t, g, teamA())
	r := rowOf(t, board, "seat-B")
	if r.State != gather.StateStale || len(r.Windows) != 2 {
		t.Fatalf("a stale row stays visible with its windows: %+v", r)
	}
	tot := board.Totals[0]
	if len(tot.Seats) != 1 || tot.Seats[0] != "seat-A" || len(tot.Excluded) != 1 || tot.Excluded[0] != "seat-B" {
		t.Fatalf("total %+v", tot)
	}
	if tot.Windows[0].Hundredths != 3000 {
		t.Fatalf("the stale figure was used: %+v", tot.Windows)
	}
}

func TestSeatsOnOneGroupWithEqualWindowsCountOnce(t *testing.T) {
	w := windows(40, 10, epoch.Add(time.Hour))
	bus := &fakeBus{replies: map[string][]gather.Reply{"team-A": {
		{Sender: "seat-A", Answer: answer(epoch, w)}, {Sender: "seat-B", Answer: answer(epoch, w)}, {Sender: "seat-C", Answer: answer(epoch, windows(5, 5, epoch.Add(time.Hour)))},
	}}}
	g := newGatherer(bus, nil, &bytes.Buffer{})
	g.Group = func(_, seat string) string {
		if seat == "seat-C" {
			return "g2"
		}
		return "g1"
	}
	board := run(t, g, teamA())
	if len(board.Totals) != 2 {
		t.Fatalf("totals %+v", board.Totals)
	}
	g1 := board.Totals[0]
	if g1.Group != "g1" || len(g1.Seats) != 2 || g1.Windows[0].Hundredths != 4000 || g1.Disagree {
		t.Fatalf("two seats on one group are one figure, not 80: %+v", g1)
	}
}

func twoSeatTotal(t *testing.T, older, newer []proto.TokensWindow) gather.Total {
	t.Helper()
	bus := &fakeBus{replies: map[string][]gather.Reply{"team-A": {
		{Sender: "seat-A", Answer: answer(epoch.Add(-5*time.Minute), older)},
		{Sender: "seat-B", Answer: answer(epoch.Add(-time.Minute), newer)},
	}}}
	g := newGatherer(bus, nil, &bytes.Buffer{})
	g.Group = func(string, string) string { return "g1" }
	return run(t, g, teamA()).Totals[0]
}

func TestRoutineDriftIsNotADisagreementAndTheFreshestFigureWins(t *testing.T) {
	tot := twoSeatTotal(t, windows(40, 10, epoch.Add(time.Hour)), windows(42, 10, epoch.Add(time.Hour)))
	if tot.Disagree || tot.Windows[0].Hundredths != 4200 {
		t.Fatalf("usage that only ticked up between two reads is not a conflict: %+v", tot)
	}
}

func TestDifferingResetsAreADisagreement(t *testing.T) {
	tot := twoSeatTotal(t, windows(40, 10, epoch.Add(time.Hour)), windows(42, 10, epoch.Add(2*time.Hour)))
	if !tot.Disagree || tot.Windows[0].Hundredths != 4200 {
		t.Fatalf("two resets for one window are a conflict: %+v", tot)
	}
}

func TestAnOlderReadingAboveTheNewerOneIsADisagreement(t *testing.T) {
	tot := twoSeatTotal(t, windows(45, 10, epoch.Add(time.Hour)), windows(42, 10, epoch.Add(time.Hour)))
	if !tot.Disagree || tot.Windows[0].Hundredths != 4200 {
		t.Fatalf("usage that went down inside one window is a conflict: %+v", tot)
	}
}

func TestADifferentWindowSetIsADisagreement(t *testing.T) {
	tot := twoSeatTotal(t, windows(40, 10, epoch.Add(time.Hour))[:1], windows(42, 10, epoch.Add(time.Hour)))
	if !tot.Disagree {
		t.Fatalf("one seat reads a window the other does not: %+v", tot)
	}
}

func TestSeatSideStaleIsNamedInExcluded(t *testing.T) {
	bus := &fakeBus{replies: map[string][]gather.Reply{"team-A": {
		{Sender: "seat-A", Answer: answer(epoch.Add(-time.Minute), windows(30, 5, epoch.Add(time.Hour)))},
		{Sender: "seat-B", Answer: proto.TokensAnswer{Reason: proto.TokensStale, ReadMs: epoch.Add(-time.Minute).UnixMilli()}},
	}}}
	g := newGatherer(bus, nil, &bytes.Buffer{})
	g.Group = func(string, string) string { return "g1" }
	board := run(t, g, teamA())
	if r := rowOf(t, board, "seat-B"); r.State != gather.StateStale || len(r.Windows) != 0 {
		t.Fatalf("seat-B %+v", r)
	}
	tot := board.Totals[0]
	if len(tot.Excluded) != 1 || tot.Excluded[0] != "seat-B" || len(tot.Seats) != 1 {
		t.Fatalf("a seat-side stale answer is excluded and named: %+v", tot)
	}
}

type flakyPresence struct{ calls map[string]int }

func (p *flakyPresence) Running(team, seat string) (bool, bool, error) {
	key := team + "/" + seat
	p.calls[key]++
	if p.calls[key] > 1 {
		return false, false, errors.New("the host stopped answering")
	}
	return false, true, nil
}

func TestPresenceIsAskedOncePerSeatSoAnAbsentSeatStaysAbsent(t *testing.T) {
	bus := &fakeBus{replies: map[string][]gather.Reply{"team-A": {
		{Sender: "seat-A", Answer: answer(epoch, windows(1, 1, epoch.Add(time.Hour)))},
	}}}
	g := newGatherer(bus, &flakyPresence{calls: map[string]int{}}, &bytes.Buffer{})
	board := run(t, g, gather.Team{ID: "team-A", Seats: []gather.Seat{{Handle: "seat-A", Machine: "host-a"}, {Handle: "seat-C", Machine: "host-c"}}})
	if r := rowOf(t, board, "seat-C"); r.State != gather.StateAbsent {
		t.Fatalf("a seat the host said was down must not become no-answer when the host later errs: %+v", r)
	}
}

func TestNoGrouperMeansNoTotalsAndSaysSo(t *testing.T) {
	w := windows(1, 2, epoch.Add(time.Hour))
	bus := &fakeBus{replies: map[string][]gather.Reply{"team-A": {{Sender: "seat-A", Answer: answer(epoch, w)}}}}
	board := run(t, newGatherer(bus, nil, &bytes.Buffer{}), teamA())
	if len(board.Totals) != 0 || board.Ungrouped != 1 {
		t.Fatalf("nothing is grouped by a guess: totals %+v ungrouped %d", board.Totals, board.Ungrouped)
	}
}

func TestPastResetIsShownAsWindowReset(t *testing.T) {
	w := windows(90, 10, epoch.Add(-time.Minute))
	w[1].ResetsAt = epoch.Add(time.Hour)
	bus := &fakeBus{replies: map[string][]gather.Reply{"team-A": {{Sender: "seat-A", Answer: answer(epoch, w)}}}}
	r := rowOf(t, run(t, newGatherer(bus, nil, &bytes.Buffer{}), teamA()), "seat-A")
	if !r.Windows[0].Reset || r.Windows[1].Reset {
		t.Fatalf("windows %+v", r.Windows)
	}
}

func TestReadInTheFutureIsUnreadableInvalid(t *testing.T) {
	bus := &fakeBus{replies: map[string][]gather.Reply{"team-A": {{Sender: "seat-A", Answer: answer(epoch.Add(time.Hour), windows(1, 1, epoch.Add(2*time.Hour)))}}}}
	if r := rowOf(t, run(t, newGatherer(bus, nil, &bytes.Buffer{}), teamA()), "seat-A"); r.State != gather.StateUnreadable || r.Reason != proto.TokensInvalid {
		t.Fatalf("%+v", r)
	}
}

func TestNewestAnswerOfASenderWins(t *testing.T) {
	bus := &fakeBus{replies: map[string][]gather.Reply{"team-A": {
		{Sender: "seat-A", Answer: answer(epoch.Add(-3*time.Minute), windows(10, 10, epoch.Add(time.Hour)))},
		{Sender: "seat-A", Answer: answer(epoch.Add(-time.Minute), windows(20, 10, epoch.Add(time.Hour)))},
	}}}
	if r := rowOf(t, run(t, newGatherer(bus, nil, &bytes.Buffer{}), teamA()), "seat-A"); r.Windows[0].Hundredths != 2000 {
		t.Fatalf("%+v", r)
	}
}

func TestLogLinesNameOnlySeatTeamAndReason(t *testing.T) {
	bus := &fakeBus{
		replies: map[string][]gather.Reply{"team-A": {{Sender: "seat-Z", Answer: answer(epoch, windows(1, 1, epoch.Add(time.Hour)))}}},
		postErr: map[string]error{"team-B": errors.New("secret-bearing error text")},
	}
	var log bytes.Buffer
	run(t, newGatherer(bus, nil, &log), teamA(), gather.Team{ID: "team-B", Seats: []gather.Seat{{Handle: "seat-D"}}})
	if log.Len() == 0 {
		t.Fatal("nothing logged for an unreachable team")
	}
	for _, line := range strings.Split(strings.TrimSpace(log.String()), "\n") {
		if !strings.HasPrefix(line, "teamchat: tokens ") || strings.Contains(line, "secret") {
			t.Fatalf("log line %q", line)
		}
	}
}

func TestContextCancelStopsTheWait(t *testing.T) {
	g := newGatherer(&fakeBus{}, nil, &bytes.Buffer{})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	board, err := g.Gather(ctx, []gather.Team{teamA()})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err %v board %+v", err, board)
	}
}

func TestMisconfiguredGathererIsRefused(t *testing.T) {
	board, err := (gather.Gatherer{}).Gather(context.Background(), nil)
	if err == nil {
		t.Fatalf("a gatherer with no bus, clock or wait is refused: %+v", board)
	}
}
