package link

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"slices"
	"strings"
	"sync"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/engine"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// holdKept is the hold of the record of holds itself: it cannot be read or kept.
const holdKept = "kept"

// fixKeptUnreadable and fixKeptWrite are the next step for a record of holds that cannot be read,
// and for one that cannot be kept.
const (
	fixKeptUnreadable = "remove holds.json from the run directory; the link writes it again by itself when a hold is next kept"
	fixKeptWrite      = "free the disk or repair the run directory, or let go of a hold by telling the session a signal or notice; the link writes it again by itself"
)

// What a signal cannot be, as the hold says it.
const (
	whatUntimed = "cannot be timed"
	whatUntold  = "cannot be told"
)

// keptHolds is holds.json as the link last wrote or read it (Plan 00012 Task 2.7): the signals and
// notices it holds the seat for, by identity, so a restart of the link shows them still. They are
// let go only when the session is warned (the signal taken, the notice told) or the input is fixed.
type keptHolds struct {
	mu   sync.Mutex
	file state.Holds
}

// restoreHolds shows what the link before this one held the seat for: each hold of the record, as
// it was held, without meeting its input again. A record that cannot be read is shown as a hold,
// never taken for none.
func (l *link) restoreHolds() {
	run := l.cfg.Layout.Run(l.cfg.Run)
	h, err := state.Read(l.cfg.RunRoot, run.Holds(), state.MaxHolds, state.DecodeHolds)
	if errors.Is(err, fs.ErrNotExist) {
		return
	}
	if err != nil {
		l.hold(holdKept, "the record of held signals and notices cannot be read", err, fixKeptUnreadable)
		return
	}
	l.kept.mu.Lock()
	l.kept.file = h
	l.kept.mu.Unlock()
	for _, x := range h.Held {
		l.holds.set(x.Kind, restoredHold(x))
	}
	l.debt.poke()
}

// restoredHold is the seat's hold for x, which a restart shows.
func restoredHold(x state.Hold) engine.SeatHold {
	if x.Kind == state.HoldMembership {
		return engine.SeatHold{Cause: "a membership notice cannot be told: it was held before a restart (notice " + x.ID + ")", Fix: fixNotice}
	}
	what := whatUntold
	if x.Why == state.WhyUntimed {
		what = whatUntimed
	}
	return engine.SeatHold{Cause: "the operator signal " + x.ID + " " + what + ": it was held before a restart", Fix: fixSignal}
}

// keep records the hold of kind and id in holds.json; a record that cannot take it or be written
// is shown as a hold of its own.
func (l *link) keep(kind, id, why string) {
	l.kept.mu.Lock()
	defer l.kept.mu.Unlock()
	next := state.Holds{Held: slices.Clone(l.kept.file.Held)}
	if err := next.Keep(kind, id, why); err != nil {
		l.hold(holdKept, "a hold cannot be kept across a restart", err, fixKeptWrite)
		return
	}
	l.writeKeptLocked(next)
}

// forget lets go of the holds of kind in holds.json, as the session is warned or the input fixed.
func (l *link) forget(kind string) {
	l.kept.mu.Lock()
	defer l.kept.mu.Unlock()
	next := state.Holds{Held: slices.Clone(l.kept.file.Held)}
	if !next.Release(kind) {
		return
	}
	l.writeKeptLocked(next)
}

func (l *link) writeKeptLocked(next state.Holds) {
	run := l.cfg.Layout.Run(l.cfg.Run)
	if err := state.Write(l.cfg.RunRoot, run.Holds(), next); err != nil {
		l.hold(holdKept, "the held signals and notices cannot be recorded in holds.json", err, fixKeptWrite)
		return
	}
	l.kept.file = next
	l.release(holdKept)
}

// noticeID is the identity of a membership notice: a digest of the teams it names and the line
// each is named under, never of the handles, roles or reasons it says.
func noticeID(m proto.Membership) string {
	var lines []string
	for _, t := range m.Joined {
		lines = append(lines, "joined "+t.Team)
	}
	for _, t := range m.Roles {
		lines = append(lines, "role "+t.Team)
	}
	for _, t := range m.Coordinators {
		lines = append(lines, "coordinator "+t.Team)
	}
	for _, t := range m.Left {
		lines = append(lines, "left "+t.Team)
	}
	slices.Sort(lines)
	sum := sha256.Sum256([]byte(strings.Join(lines, "\n")))
	return hex.EncodeToString(sum[:8])
}
