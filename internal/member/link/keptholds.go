package link

//startpath:out-file the holds table and holds.json: hold is the surfacing of a failure, told once for each distinct hold, and a record that cannot be read or written is itself shown as a hold

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/engine"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// holdKept is the hold of the record of holds itself: it cannot be read, kept or is overflowed.
const holdKept = "kept"

// The next step for a record of holds that cannot be read, that cannot be kept, and that has
// dropped a hold for want of room. Each names the one deliberate action that clears it.
const (
	fixKeptUnreadable = "remove holds.json from the run directory, then restart the member; the link writes it again when a hold is next kept, and until then no hold is kept across a restart"
	fixKeptWrite      = "free the disk or repair the run directory; the link writes holds.json again, with every hold it carries, when a hold is next kept or ends, and lets a hold go only once it is written; to clear it without that, remove holds.json and restart the member"
	fixKeptOverflow   = "deal with the held signals and notices shown, then remove holds.json from the run directory and restart the member; the holds dropped for want of room are not recorded"
)

// What a signal cannot be, as the hold says it.
const (
	whatUntimed = "cannot be timed"
	whatUntold  = "cannot be told"
)

// untimedHoldSpan is how long a signal that cannot be timed stays held: the longest a signal can
// run (a week, state's rule for its minutes), after which it is moot.
const untimedHoldSpan = 7 * 24 * time.Hour

// keptHolds is holds.json as the link last wrote or read it (Plan 00012 Task 2.7): the signals and
// notices it holds the seat for, by identity, so a restart of the link shows them still. A hold
// is let go when the session is warned (the signal taken, the notice told), when a signal's own
// time has passed, or when the file is deliberately removed. unreadable is a record the link could
// not read: it is never written over.
type keptHolds struct {
	mu         sync.Mutex
	file       state.Holds
	unreadable bool
}

// holdKey is the key of the hold of kind and id: one hold for each identity.
func holdKey(kind, id string) string { return kind + " " + id }

// restoreHolds shows what the link before this one held the seat for: each hold of the record, as
// it was held, without meeting its input again, and told on stderr. A record that cannot be read
// is shown as a hold and left as it is, never taken for none.
func (l *link) restoreHolds() {
	run := l.cfg.Layout.Run(l.cfg.Run)
	h, err := state.Read(l.cfg.RunRoot, run.Holds(), state.MaxHolds, state.DecodeHolds)
	if errors.Is(err, fs.ErrNotExist) {
		return
	}
	if err != nil {
		l.kept.mu.Lock()
		l.kept.unreadable = true
		l.kept.mu.Unlock()
		l.hold(holdKept, "the record of held signals and notices cannot be read", err, fixKeptUnreadable)
		return
	}
	l.kept.mu.Lock()
	l.kept.file = h
	l.kept.mu.Unlock()
	l.expireHolds()
	l.kept.mu.Lock()
	restored := slices.Clone(l.kept.file.Held)
	l.kept.mu.Unlock()
	for _, x := range restored {
		if l.holds.set(holdKey(x.Kind, x.ID), restoredHold(x)) {
			l.logf("link: restored the hold of %s %s from holds.json", x.Kind, x.ID)
		}
	}
	if h.Overflow {
		l.hold(holdKept, overflowCause, state.ErrHoldsFull, fixKeptOverflow)
	}
	l.debt.poke()
}

const overflowCause = "a hold was dropped for want of room in holds.json and is not kept across a restart"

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

// keep records the hold x in holds.json. A hold the file has no room for marks the record
// overflowed, which is shown and kept; a record that cannot be written is shown as a hold of its
// own; a record that could not be read is never written over.
func (l *link) keep(x state.Hold) {
	l.kept.mu.Lock()
	defer l.kept.mu.Unlock()
	if l.kept.unreadable {
		return
	}
	next := l.kept.file.Clone()
	if err := next.Keep(x); err != nil {
		l.logf("link: the hold of %s %s is not recorded: %v", x.Kind, x.ID, err)
	}
	l.kept.file = next // memory is the source: a write that fails is carried by the next one
	l.writeKeptLocked(next)
}

// forgetKind lets go of every hold of kind in holds.json, and is whether the file holds none.
func (l *link) forgetKind(kind string) bool {
	l.kept.mu.Lock()
	defer l.kept.mu.Unlock()
	if l.kept.unreadable {
		return true
	}
	next := l.kept.file.Clone()
	next.Held = slices.DeleteFunc(next.Held, func(x state.Hold) bool { return x.Kind == kind })
	if len(next.Held) == len(l.kept.file.Held) {
		return true
	}
	return l.writeKeptLocked(next)
}

// releaseKind lets go of every hold of kind, file first: the input of that kind is fixed, whatever
// its identity, as a notice told is for any earlier one that could not be.
func (l *link) releaseKind(kind string) {
	if l.forgetKind(kind) {
		l.holds.releasePrefix(kind + " ")
	}
	l.debt.poke()
}

// forgetSignal lets go of the hold of the signal id in holds.json, and is whether the file does not
// hold it: a hold is let go from memory only once the file says so.
func (l *link) forgetSignal(id string) bool {
	l.kept.mu.Lock()
	defer l.kept.mu.Unlock()
	if l.kept.unreadable {
		return true
	}
	next := l.kept.file.Clone()
	if !next.Release(state.HoldSignal, id) {
		return true
	}
	return l.writeKeptLocked(next)
}

// releaseSignal lets go of the hold of the signal id as the session is warned: the file first, then
// the hold shown, so a failed write keeps the hold and a restart never brings back one that was let go.
func (l *link) releaseSignal(id string) {
	if l.forgetSignal(id) {
		l.holds.release(holdKey(state.HoldSignal, id))
	}
	l.debt.poke()
}

// expireHolds lets go of the holds whose own time has passed, file first.
func (l *link) expireHolds() {
	l.kept.mu.Lock()
	defer l.kept.mu.Unlock()
	if l.kept.unreadable {
		return
	}
	now := l.cfg.Clock.WallMS()
	next := l.kept.file.Clone()
	var gone []state.Hold
	next.Held = slices.DeleteFunc(next.Held, func(x state.Hold) bool {
		over := x.Until > 0 && now >= x.Until
		if over {
			gone = append(gone, x)
		}
		return over
	})
	if len(gone) == 0 || !l.writeKeptLocked(next) {
		return
	}
	for _, x := range gone {
		l.holds.release(holdKey(x.Kind, x.ID))
	}
	l.debt.poke()
}

// writeKeptLocked writes next as holds.json and is whether it was written. A record that has
// dropped a hold stays a hold of its own, so a write never lets it go.
func (l *link) writeKeptLocked(next state.Holds) bool {
	run := l.cfg.Layout.Run(l.cfg.Run)
	if err := state.Write(l.cfg.RunRoot, run.Holds(), next); err != nil {
		l.hold(holdKept, "the held signals and notices cannot be recorded in holds.json", err, fixKeptWrite)
		return false
	}
	l.kept.file = next
	if next.Overflow {
		l.hold(holdKept, overflowCause, state.ErrHoldsFull, fixKeptOverflow)
	} else {
		l.release(holdKept)
	}
	return true
}

// signalHoldEnd is the wall time, in milliseconds, at which the hold of s is moot: the signal's
// own end, or for one that cannot be timed the longest a signal can run from now.
func (l *link) signalHoldEnd(s state.OperatorSignal) int64 {
	if end, err := s.UntilMS(); err == nil {
		return end
	}
	return l.cfg.Clock.WallMS() + untimedHoldSpan.Milliseconds()
}

// noticeID is the identity of a membership notice: a digest of the teams it names, never of the
// handles, roles or reasons it says. It is the teams alone, not the line each is named under or why
// the notice could not be told, so the same teams told again, repaired, is the identity that lets the
// hold go; and a different bad notice for the same teams is the same hold, its reason replaced.
func noticeID(m proto.Membership) string {
	var teams []string
	for _, t := range m.Joined {
		teams = append(teams, t.Team)
	}
	for _, t := range m.Roles {
		teams = append(teams, t.Team)
	}
	for _, t := range m.Coordinators {
		teams = append(teams, t.Team)
	}
	for _, t := range m.Left {
		teams = append(teams, t.Team)
	}
	slices.Sort(teams)
	sum := sha256.Sum256([]byte(strings.Join(slices.Compact(teams), "\n")))
	return hex.EncodeToString(sum[:8])
}
