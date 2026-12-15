// Package gather is the coordinator's side of the token board (Plan 00017 Phase 3): it posts the
// `tokens` request into each team the coordinator belongs to, collects the answers until a bounded
// wait ends on an injected clock, and merges them into one Board. The roster, not the answers,
// decides the rows (D5): every rostered seat has one row, and a sender that is not on the roster is
// shown as unexpected and never merged. Nothing is guessed and nothing is dropped: an absent,
// silent, unreadable, unexpected or stale seat and an unreachable team are each shown by name, and
// an incomplete board says so (Board.Complete).
//
// The answer carries no token name (the owner holds that decision), so totals are grouped by the
// Gatherer's Group function, an opaque key a caller supplies once the wire can name a token. With
// no Group nothing is grouped by a guess: Board.Ungrouped counts the rows left out of a total.
package gather

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"slices"
	"time"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/tokenboard/leakcheck"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/tokenboard/report"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// maxSkew is how far ahead of the coordinator's clock a seat's read may be before the answer is
// refused as invalid.
const maxSkew = time.Minute

// State is a row's state, the closed set of D5 and D6.
type State string

// The states a row has.
const (
	StateReported    State = "reported"
	StateAbsent      State = "absent"
	StateNoAnswer    State = "no-answer"
	StateUnreadable  State = "unreadable"
	StateUnexpected  State = "unexpected"
	StateStale       State = "stale"
	StateUnreachable State = "team unreachable"
)

// Seat is a rostered seat the request is for: its handle and the machine its handle names.
type Seat struct {
	Handle, Machine string
}

// Team is a team the coordinator belongs to and its rostered seats, the coordinator's own seat
// not among them.
type Team struct {
	ID    string
	Seats []Seat
}

// Reply is one answer a team's room holds: the sender's ID and its decoded answer.
type Reply struct {
	Sender string
	Answer proto.TokensAnswer
}

// Bus posts the request into a team's room and reads the answers to it.
type Bus interface {
	// Post sends the `tokens` request to the team and returns its event ID.
	Post(ctx context.Context, team string) (string, error)
	// Replies are the answers to the request seen so far; each call returns all of them.
	Replies(ctx context.Context, team, request string) ([]Reply, error)
}

// Presence is the host's view of whether a seat runs. known is false when it has no verdict,
// which shows the seat as no-answer, never as absent.
type Presence interface {
	Running(team, seat string) (running, known bool, err error)
}

// Clock is the gather's time and its wait; a test's is fake.
type Clock interface {
	Now() time.Time
	Sleep(ctx context.Context, d time.Duration) error
}

// Window is one usage window of a row. Reset is true when its reset time is past: the old
// percentage is then no figure at all.
type Window struct {
	Name string
	// Hundredths is the percent used in hundredths of a percent (2550 is 25.5 percent).
	Hundredths int64
	ResetsAt   time.Time
	Reset      bool
}

// Row is one seat of one team.
type Row struct {
	Team, Seat, Machine string
	State               State
	// Reason is the closed reason an answer gave when it has no windows, or stale.
	Reason  string
	Windows []Window
	ReadAt  time.Time
	Age     time.Duration
	// Group is the opaque key totals are grouped by, "" for none.
	Group string
}

// Total is one group's figure: the freshest figure of the seats counted, never a sum.
type Total struct {
	Group string
	// Seats are the seats counted; Excluded are the stale seats left out.
	Seats, Excluded []string
	Windows         []Window
	// Disagree is true when a counted seat's windows differ from the freshest figure.
	Disagree bool
}

// Board is the gathered result.
type Board struct {
	Rows        []Row
	Totals      []Total
	Unreachable []string
	// Ungrouped counts the rows with a figure that no total holds, for want of a group.
	Ungrouped int
}

// Complete is whether every rostered seat reported and every team was reached: a board that is
// not complete must not be read as one that is (D8).
func (b Board) Complete() bool {
	if len(b.Unreachable) > 0 {
		return false
	}
	for _, r := range b.Rows {
		if r.State != StateReported {
			return false
		}
	}
	return true
}

// Gatherer gathers the board. Bus, Clock and a positive Wait and Poll are required.
type Gatherer struct {
	Bus Bus
	// Presence is optional: without it every silent seat is no-answer.
	Presence Presence
	Clock    Clock
	// Wait bounds the collection, Poll is the interval between reads.
	Wait, Poll time.Duration
	// MaxAge is D6's staleness threshold, report.DefaultMaxAge when zero.
	MaxAge time.Duration
	// Group names a seat's group for the totals; nil groups nothing.
	Group func(team, seat string) string
	// Log takes the diagnostics, os.Stderr when nil. A line names a team, a seat and a reason code.
	Log io.Writer
}

var plainID = regexp.MustCompile(`^[A-Za-z0-9@_.+:-]{1,128}$`)

type teamRun struct {
	team    Team
	request string
	down    bool
	// replies is each sender's newest answer.
	replies map[string]Reply
	expect  []string
	// absent is the seats the host said are down, asked once when the team was posted to.
	absent map[string]bool
}

// Gather posts the request to every team, collects until each expected seat has answered or the
// wait ends, and builds the board. A team that cannot be posted to or read is unreachable; a
// failure of the presence source, the clock's wait or the log is an error.
func (g Gatherer) Gather(ctx context.Context, teams []Team) (Board, error) {
	if g.Bus == nil || g.Clock == nil || g.Wait <= 0 || g.Poll <= 0 {
		return Board{}, errors.New("the token board needs a bus, a clock, a wait and a poll interval")
	}
	if err := ctx.Err(); err != nil {
		return Board{}, err
	}
	l := &logger{w: g.Log}
	runs := make([]*teamRun, 0, len(teams))
	for _, t := range teams {
		tr := &teamRun{team: t, replies: map[string]Reply{}}
		expect, absent, err := g.expected(t)
		if err != nil {
			return Board{}, err
		}
		tr.expect, tr.absent = expect, absent
		id, err := g.Bus.Post(ctx, t.ID)
		if err != nil {
			tr.down = true
			l.printf("teamchat: tokens team=%s unreachable reason=post-failed", t.ID)
		}
		tr.request = id
		runs = append(runs, tr)
	}
	if err := g.collect(ctx, runs, l); err != nil {
		return Board{}, err
	}
	board := g.build(runs, l)
	return board, l.err
}

// expected is the handles a team is waited on for: every rostered seat the host does not know to
// be down, and the seats the host said are down. The host is asked once per seat, so one answer
// decides both.
func (g Gatherer) expected(t Team) ([]string, map[string]bool, error) {
	var out []string
	absent := map[string]bool{}
	for _, s := range t.Seats {
		running, known, err := g.running(t.ID, s.Handle)
		if err != nil {
			return nil, nil, fmt.Errorf("whether seat %s of team %s runs: %w", s.Handle, t.ID, err)
		}
		if known && !running {
			absent[s.Handle] = true
			continue
		}
		out = append(out, s.Handle)
	}
	return out, absent, nil
}

func (g Gatherer) running(team, seat string) (bool, bool, error) {
	if g.Presence == nil {
		return false, false, nil
	}
	return g.Presence.Running(team, seat)
}

func (g Gatherer) collect(ctx context.Context, runs []*teamRun, l *logger) error {
	deadline := g.Clock.Now().Add(g.Wait)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		pending := false
		for _, tr := range runs {
			if tr.down {
				continue
			}
			replies, err := g.Bus.Replies(ctx, tr.team.ID, tr.request)
			if err != nil {
				tr.down = true
				l.printf("teamchat: tokens team=%s unreachable reason=read-failed", tr.team.ID)
				continue
			}
			tr.merge(replies)
			pending = pending || !tr.answered()
		}
		if !pending || !g.Clock.Now().Before(deadline) {
			return nil
		}
		if err := g.Clock.Sleep(ctx, g.Poll); err != nil {
			return err
		}
	}
}

// merge keeps each sender's newest answer.
func (tr *teamRun) merge(replies []Reply) {
	for _, r := range replies {
		if old, ok := tr.replies[r.Sender]; !ok || r.Answer.ReadMs >= old.Answer.ReadMs {
			tr.replies[r.Sender] = r
		}
	}
}

func (tr *teamRun) answered() bool {
	for _, h := range tr.expect {
		if _, ok := tr.replies[h]; !ok {
			return false
		}
	}
	return true
}

func (g Gatherer) build(runs []*teamRun, l *logger) Board {
	now := g.Clock.Now()
	maxAge := g.MaxAge
	if maxAge <= 0 {
		maxAge = report.DefaultMaxAge
	}
	var board Board
	for _, tr := range runs {
		if tr.down {
			board.Unreachable = append(board.Unreachable, tr.team.ID)
			for _, s := range tr.team.Seats {
				board.Rows = append(board.Rows, Row{Team: tr.team.ID, Seat: s.Handle, Machine: s.Machine, State: StateUnreachable})
			}
			continue
		}
		known := map[string]bool{}
		for _, s := range tr.team.Seats {
			known[s.Handle] = true
			board.Rows = append(board.Rows, g.rowFor(tr, s, now, maxAge))
		}
		var strangers []string
		for sender := range tr.replies {
			if !known[sender] {
				strangers = append(strangers, sender)
			}
		}
		slices.Sort(strangers)
		for _, sender := range strangers {
			name := seatText(sender)
			l.printf("teamchat: tokens team=%s seat=%s state=unexpected", tr.team.ID, name)
			board.Rows = append(board.Rows, Row{Team: tr.team.ID, Seat: name, State: StateUnexpected})
		}
	}
	board.Totals, board.Ungrouped = g.totals(board.Rows)
	return board
}

func (g Gatherer) rowFor(tr *teamRun, s Seat, now time.Time, maxAge time.Duration) Row {
	row := Row{Team: tr.team.ID, Seat: s.Handle, Machine: s.Machine, State: StateNoAnswer}
	if g.Group != nil {
		row.Group = g.Group(tr.team.ID, s.Handle)
	}
	reply, answered := tr.replies[s.Handle]
	if !answered {
		if tr.absent[s.Handle] {
			row.State = StateAbsent
		}
		return row
	}
	a := reply.Answer
	row.ReadAt = time.UnixMilli(a.ReadMs).UTC()
	if row.ReadAt.After(now.Add(maxSkew)) {
		row.State, row.Reason, row.ReadAt = StateUnreadable, proto.TokensInvalid, time.Time{}
		return row
	}
	row.Age = max(now.Sub(row.ReadAt), 0)
	for _, w := range a.Windows {
		row.Windows = append(row.Windows, Window{Name: w.Window, Hundredths: w.Hundredths, ResetsAt: w.ResetsAt, Reset: w.ResetsAt.Before(now)})
	}
	switch {
	case a.Reason == proto.TokensStale:
		row.State, row.Reason = StateStale, a.Reason
	case a.Reason != "":
		row.State, row.Reason = StateUnreadable, a.Reason
	case row.Age > maxAge:
		row.State, row.Reason = StateStale, proto.TokensStale
	default:
		row.State = StateReported
	}
	return row
}

// totals is one figure per group: the freshest of its counted seats (reported rows), the stale
// rows named as excluded. A row with no group is counted in ungrouped.
func (g Gatherer) totals(rows []Row) ([]Total, int) {
	var totals []Total
	ungrouped := 0
	index := map[string]int{}
	for _, r := range rows {
		if r.State != StateReported && r.State != StateStale {
			continue
		}
		if r.Group == "" {
			ungrouped++
			continue
		}
		i, ok := index[r.Group]
		if !ok {
			i = len(totals)
			index[r.Group] = i
			totals = append(totals, Total{Group: r.Group})
		}
		if r.State == StateStale {
			totals[i].Excluded = append(totals[i].Excluded, r.Seat)
			continue
		}
		totals[i].Seats = append(totals[i].Seats, r.Seat)
	}
	for i := range totals {
		totals[i].Windows, totals[i].Disagree = freshest(rows, totals[i].Group)
	}
	return totals, ungrouped
}

// freshest is the windows of the group's newest reported row, and whether another reported row
// of the group conflicts with it. Two reads at different instants differ by usage that ticked up,
// which is not a conflict; a conflict is a different window set, a different reset for one
// window, or an older reading above the newer one inside the same window.
func freshest(rows []Row, group string) ([]Window, bool) {
	var best *Row
	for i := range rows {
		r := &rows[i]
		if r.State == StateReported && r.Group == group && (best == nil || r.ReadAt.After(best.ReadAt)) {
			best = r
		}
	}
	if best == nil {
		return nil, false
	}
	disagree := false
	for _, r := range rows {
		if r.State == StateReported && r.Group == group && conflicts(r.Windows, best.Windows) {
			disagree = true
		}
	}
	return best.Windows, disagree
}

// conflicts is whether an older reading cannot be an earlier read of the newer one's windows.
func conflicts(older, newer []Window) bool {
	if len(older) != len(newer) {
		return true
	}
	for i := range older {
		o, n := older[i], newer[i]
		if o.Name != n.Name || !o.ResetsAt.Equal(n.ResetsAt) || o.Hundredths > n.Hundredths {
			return true
		}
	}
	return false
}

// seatText is a sender as a row and a log line show it: a plain ID that holds no credential
// shape, else a fixed word. A sender outside the roster is a string another member chose.
func seatText(s string) string {
	if _, leak := leakcheck.Leak(s); leak || !plainID.MatchString(s) {
		return "(withheld)"
	}
	return s
}

// logger writes the diagnostic lines and keeps the first write failure.
type logger struct {
	w   io.Writer
	err error
}

func (l *logger) printf(format string, args ...any) {
	w := l.w
	if w == nil {
		w = os.Stderr
	}
	if _, err := fmt.Fprintf(w, format+"\n", args...); err != nil && l.err == nil {
		l.err = fmt.Errorf("write the token board log line: %w", err)
	}
}
