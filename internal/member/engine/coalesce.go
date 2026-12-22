package engine

//startpath:out-file the engine's work once a team is held (delivery, sends, status, questions, reports, the state goroutine): not the add of a team, whose errors are returned to the verb that asked

import (
	"context"
	"time"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/records"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// The coalesce windows (Plan 00267 Tasks 7.1 and 7.5; B 2.7.3), on the boot clock. A team's
// pending items are held until they are quiet, so a burst costs the session one turn, not one per
// pace slot:
//
//   - agent items: until coalesceQuiet has passed since the newest, at most coalesceCeiling after
//     the oldest. 2 s is the pace a burst was already split by (paceWait), so a burst that
//     arrived within it before now arrives whole; 10 s bounds how late any item can be.
//   - HUMAN items skip that window for their own: until humanSettle has passed since the newest
//     HUMAN item, at most humanCeiling after the oldest. 3 s covers a person sending one thought
//     in two or three short posts; 10 s bounds how late the first can be. What else is pending
//     goes with them.
//   - a halt ping skips both: the team's delivery goes at once, with whatever is pending.
const (
	coalesceQuiet   = 2 * time.Second
	coalesceCeiling = 10 * time.Second
	humanSettle     = 3 * time.Second
	humanCeiling    = 10 * time.Second
	// typingCap bounds how long a human's typing holds their items (Plan 00008, issue 42): a
	// typing flag the client never clears cannot hold a delivery past it.
	typingCap = 60 * time.Second
)

// window is the hold a delivery waits out: quiet and ceiling for agent items, settle and
// settleCeiling for HUMAN ones, typingCap for HUMAN ones while a human types. The zero window holds
// nothing.
type window struct {
	quiet, ceiling, settle, settleCeiling, typingCap time.Duration
}

// coalesce is the window every engine holds by.
var coalesce = window{
	quiet: coalesceQuiet, ceiling: coalesceCeiling, settle: humanSettle, settleCeiling: humanCeiling, typingCap: typingCap,
}

// windowOf is the window a team's deliveries wait out: the engine's, with each bound the team's
// roster sets (roster limits, Plan 00008) in its place. A limit the roster does not carry (zero)
// stays the engine's, and a ceiling is never under the settle it bounds. An engine that holds
// nothing holds nothing for any team.
func (e *Engine) windowOf(h *held) window {
	w := e.coalescing
	if w == (window{}) || h.roster == nil {
		return w
	}
	l := h.roster.Limits
	seconds := func(n int64, def time.Duration) time.Duration {
		if n <= 0 {
			return def
		}
		return time.Duration(n) * time.Second
	}
	w.quiet = seconds(l.CoalesceQuietS, w.quiet)
	w.ceiling = max(seconds(l.CoalesceCeilingS, w.ceiling), w.quiet)
	w.settle = seconds(l.HumanSettleS, w.settle)
	w.settleCeiling = max(seconds(l.HumanCeilingS, w.settleCeiling), w.settle)
	w.typingCap = seconds(l.TypingCapS, w.typingCap)
	return w
}

// typing is what the link knows of the team's humans typing: whether one is now, and when the
// last typing ended (0 for none), on the boot clock.
type typing struct {
	active bool
	ended  time.Duration
}

// arrival is one deliverable item as the window weighs it: when the link first saw it pending,
// on the boot clock, and whether it is a HUMAN item or a halt ping.
type arrival struct {
	at          time.Duration
	human, halt bool
}

// arrivalOf is p as the window weighs it, first seen at at.
func arrivalOf(p state.Pending, at time.Duration) arrival {
	return arrival{
		at:    at,
		human: p.Item == records.KindHuman,
		halt:  p.Item == records.KindPing && p.Verb != nil && *p.Verb == proto.VerbHalt,
	}
}

// dueAt is when a team's delivery of items may go: 0 (now) for none or a halt ping; else, with
// a HUMAN item, the human settle over the HUMAN items; else the agent window over them all.
//
// Every HUMAN item restarts the settle, whichever human sent it: a delivery goes once each
// human's posts are quiet, which is the same instant as the last HUMAN item's settle, and the
// ceiling from the first HUMAN item still bounds it.
func (w window) dueAt(items []arrival) time.Duration {
	return w.dueAtTyping(items, typing{})
}

// dueAtTyping is dueAt while the team's humans are typing as ty says: HUMAN items are held while
// one types, and for the settle after it stops, but never past typingCap from the first of them.
// Agent items and a halt ping are not held by typing.
func (w window) dueAtTyping(items []arrival, ty typing) time.Duration {
	var (
		all, human     span
		quiet, ceiling = w.quiet, w.ceiling
	)
	for _, it := range items {
		if it.halt {
			return 0
		}
		all.add(it.at)
		if it.human {
			human.add(it.at)
		}
	}
	s := all
	if human.set {
		s, quiet, ceiling = human, w.settle, w.settleCeiling
	}
	if !s.set {
		return 0
	}
	due := min(s.last+quiet, s.first+ceiling)
	if !human.set || w.typingCap <= 0 {
		return due
	}
	switch {
	case ty.active:
		return max(due, human.first+w.typingCap)
	case ty.ended > 0:
		return max(due, min(ty.ended+w.settle, human.first+w.typingCap))
	}
	return due
}

// span is the first and last of a set of arrival times.
type span struct {
	first, last time.Duration
	set         bool
}

func (s *span) add(at time.Duration) {
	if !s.set {
		*s = span{first: at, last: at, set: true}
		return
	}
	s.first, s.last = min(s.first, at), max(s.last, at)
}

// SetTyping is team.TypingSink: the users typing in a room of the team now (none for nobody). A
// change in whether anyone types moves the hold a delivery waits out, so delivery looks again.
func (e *Engine) SetTyping(ctx context.Context, t paths.TeamID, room string, users []string) error {
	return e.do(ctx, func() {
		h := e.teams[t]
		if h == nil || h.removed {
			return
		}
		if h.delivery.setTyping(room, users, e.cfg.Clock.Boot()) {
			e.poke()
		}
	})
}

// setTyping records the humans typing in a room now (none for nobody) at now, on the boot clock,
// and whether the team's humans started or stopped typing, which moves what a hold waits for. On
// the state goroutine.
func (d *deliveryState) setTyping(room string, users []string, now time.Duration) bool {
	was := d.typingNow(now).active
	if len(users) == 0 {
		delete(d.typed, room)
	} else {
		if d.typed == nil {
			d.typed = map[string]time.Duration{}
		}
		d.typed[room] = now
	}
	is := d.typingNow(now).active
	if was && !is {
		d.typingEnded = now
	}
	return was != is
}

// typingNow is what the team's humans are doing at now, as a window weighs it. A room's typing
// the link was told of longer ago than typingCap is over: a client's typing flag lasts seconds, and
// an answer lost to a restart must not leave a human typing for ever.
func (d *deliveryState) typingNow(now time.Duration) typing {
	ty := typing{ended: d.typingEnded}
	for _, at := range d.typed {
		if now < at+typingCap {
			ty.active = true
		} else {
			ty.ended = max(ty.ended, at+typingCap)
		}
	}
	return ty
}

// arrivals is the team's deliverable items as the window weighs them, each at the time the
// link first saw it pending; items no longer deliverable are forgotten. On the state goroutine.
func (d *deliveryState) arrivals(items []state.Pending, now time.Duration) []arrival {
	seen := make(map[string]time.Duration, len(items))
	out := make([]arrival, 0, len(items))
	for _, p := range items {
		at, ok := d.seen[p.ID]
		if !ok {
			at = now
		}
		seen[p.ID] = at
		out = append(out, arrivalOf(p, at))
	}
	d.seen = seen
	return out
}
