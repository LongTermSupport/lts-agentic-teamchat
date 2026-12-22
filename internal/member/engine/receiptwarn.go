package engine

//startpath:out-file the engine's work once a team is held (delivery, sends, status, questions, reports, the state goroutine): not the add of a team, whose errors are returned to the verb that asked

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/team"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// The receipt warning (issue 97): a send of this member's that has gone the team's receipt_warn_s
// with no receipt from an addressee is told to the session once, as a trailing `no receipt:` fact
// of its next delivery. It is not a TIMEOUT, which is a missing answer to a ping. A warning is
// made only after the meta room is read, so a receipt posted and not yet heard suppresses it, and
// it is stamped on the sent row (state.Sent.WarnedMS) in the write that makes it, so a restart
// makes it no more than once.

const (
	// warnMinuteMS is a minute, the unit a warning names its wait in.
	warnMinuteMS = 60_000
	// warnReadWait bounds one read of a team's meta room.
	warnReadWait = 30 * time.Second
	// maxNoReceipt bounds the warnings held for a delivery that does not go: the newest are kept.
	maxNoReceipt = 1024
)

// warnAfterMS is row r's limit in milliseconds: the roster's receipt_warn_s as cached, for a
// restart request its restart_receipt_s, else the default (the state goroutine calls no team
// method, so the team's own roster is not asked).
func (h *held) warnAfterMS(r state.Sent) int64 {
	limits := proto.DefaultLimits()
	if h.roster != nil {
		limits = h.roster.Limits
	}
	if r.Restart {
		return limits.RestartReceiptS * 1000
	}
	return limits.ReceiptWarnS * 1000
}

// warnable is whether row r is owed a warning at now under limit after: open and unwarned, past
// the limit, and not older than the limit by more than openReadMS. A row older than that is
// history the sender can read with status; it is not announced as news, which would warn every
// old row at the first start after an upgrade and ask for a read further back than the room's
// pages reach.
func warnable(r state.Sent, after, now int64) bool {
	return r.WarnedMS == 0 && r.AtMS+after <= now && now <= r.AtMS+after+openReadMS
}

// armWarn sets the one receipt warning timer for the oldest open unwarned row of any held team, or
// none when no row is owed one; on the state goroutine. Like arm's TIMEOUT timer it is armed from
// wall milliseconds, and re-armed after every change that can move it: a send, a receipt heard, a
// team added, removed or its health changed.
func (e *Engine) armWarn() {
	if e.warn != nil {
		e.warn()
		e.warn = nil
	}
	at, owed := e.nextWarn()
	if !owed {
		return
	}
	e.warn = e.cfg.Clock.AfterFunc(timeoutWait(at, e.cfg.Clock.WallMS()), e.fireWarn)
}

// nextWarn is the wall time the earliest warning falls due: an open row not yet warned, its send
// plus the team's limit, or a team's retry if later. Only socket delivery carries the fact, and a
// team with no goroutine cannot be read, so those owe none; a removed or refused store owes none.
func (e *Engine) nextWarn() (int64, bool) {
	if e.cfg.Delivery != state.DeliverySocket {
		return 0, false
	}
	var (
		at   int64
		owed bool
	)
	now := e.cfg.Clock.WallMS()
	for _, h := range e.teams {
		if !eligible(h, nil) || h.team == nil {
			continue
		}
		for _, r := range h.store.OpenSent() {
			after := h.warnAfterMS(r)
			if r.WarnedMS != 0 || now > r.AtMS+after+openReadMS {
				continue
			}
			due := max(r.AtMS+after, h.warnRetryMS)
			if !owed || due < at {
				at, owed = due, true
			}
		}
	}
	return at, owed
}

// warnJob is one team with a warning due: its goroutine, and the time of the oldest send due, from
// which its meta room is read.
type warnJob struct {
	id    paths.TeamID
	tm    team.Team
	since int64
}

// fireWarn is the timer's callback, on the clock's goroutine: the warnings due are made with the
// meta room read first, which is a network call and so never on the state goroutine.
func (e *Engine) fireWarn() {
	if err := e.makeWarnings(context.Background()); err != nil {
		e.logf("the receipt warning timer did not run: %v", err)
	}
}

// makeWarnings reads, for each team with a warning due, its meta room, and then in one store write
// hears what it read and stamps and holds a warning for each row still open and still past the
// limit. A team whose room could not be read or whose write failed is tried again a minute later,
// logged once until it succeeds. The timer is armed again at the end, so one that fired early on
// the wall clock (stepped back) only re-arms.
func (e *Engine) makeWarnings(ctx context.Context) error {
	var (
		jobs []warnJob
		busy bool
	)
	if err := e.do(ctx, func() {
		if busy = e.warnBusy; !busy {
			e.warnBusy = true
			jobs = e.warnJobs()
		}
	}); err != nil {
		return err
	}
	if busy {
		return nil
	}
	for _, j := range jobs {
		heard, readErr := readRoom(ctx, j)
		if err := e.do(ctx, func() {
			if readErr != nil {
				e.warnRefused(j.id, readErr)
				return
			}
			e.warnTeam(j.id, heard)
		}); err != nil {
			return err
		}
	}
	return e.do(ctx, e.warnDone)
}

// warnDone ends a warning run and arms the timer again; on the state goroutine.
func (e *Engine) warnDone() {
	e.warnBusy = false
	e.armWarn()
}

// warnJobs are the held teams with a row open, unwarned and past its limit now, not waiting out a
// retry; on the state goroutine.
func (e *Engine) warnJobs() []warnJob {
	now := e.cfg.Clock.WallMS()
	var out []warnJob
	for _, id := range e.order() {
		h := e.teams[id]
		if !eligible(h, nil) || h.team == nil || h.warnRetryMS > now {
			continue
		}
		if since, due := h.warnSince(now); due {
			out = append(out, warnJob{id: id, tm: h.team, since: since})
		}
	}
	return out
}

// warnSince is the time of the oldest row of h open, unwarned and past its limit at now.
func (h *held) warnSince(now int64) (int64, bool) {
	var (
		since int64
		found bool
	)
	for _, r := range h.store.OpenSent() {
		if warnable(r, h.warnAfterMS(r), now) && (!found || r.AtMS < since) {
			since, found = r.AtMS, true
		}
	}
	return since, found
}

// readRoom is the receipts posted to this member in j's meta room since its oldest send due. A
// room not joined, or a read that fails, is an error: a check that could not reach a verdict is no
// pass, so no warning is made on it.
func readRoom(ctx context.Context, j warnJob) ([]state.Heard, error) {
	if j.tm.MetaRoom().State != team.ReportsJoined {
		return nil, fmt.Errorf("team %s's meta room is not joined yet, so its receipts cannot be read", j.id)
	}
	ctx, cancel := context.WithTimeout(ctx, warnReadWait)
	defer cancel()
	heard, err := j.tm.ReadReceipts(ctx, j.since)
	if err != nil {
		return nil, fmt.Errorf("team %s's receipts were not read: %w", j.id, err)
	}
	return heard, nil
}

// warnTeam hears heard in team id's store and warns of each row still open, unwarned and past its
// limit, in one write; the warnings are then held for the team's next delivery and the delivery
// loop is woken. A write that fails is tried again a minute later. On the state goroutine.
func (e *Engine) warnTeam(id paths.TeamID, heard []state.Heard) {
	now := e.cfg.Clock.WallMS()
	var warned []proto.NoReceipt
	if err := e.changeLocked(id, func(h *held, s *state.Store) (bool, error) {
		warned = nil
		changed := hear(s, heard, h.roster)
		for _, r := range s.OpenSent() {
			if !warnable(r, h.warnAfterMS(r), now) {
				continue
			}
			fact, err := noReceiptOf(id, r, now)
			if err != nil {
				return false, err
			}
			if s.MarkWarned(r.ID, r.To, now) {
				warned = append(warned, fact)
				changed = true
			}
		}
		return changed, nil
	}); err != nil {
		e.warnRefused(id, err)
		return
	}
	h := e.teams[id]
	h.warnRetryMS, h.warnRefused = 0, false
	if len(warned) > 0 {
		kept := slices.Concat(h.delivery.noReceipt, warned)
		if over := len(kept) - maxNoReceipt; over > 0 {
			kept = slices.Clone(kept[over:])
		}
		h.delivery.noReceipt = kept
		e.poke()
	}
	e.armWarn()
}

// warnRefused is a team's warning that could not be made: tried again a minute later, and logged
// once until one succeeds; on the state goroutine.
func (e *Engine) warnRefused(id paths.TeamID, err error) {
	if h := e.teams[id]; h != nil {
		h.warnRetryMS = e.cfg.Clock.WallMS() + timeoutRetry.Milliseconds()
		if !h.warnRefused {
			e.logf("team %s: the receipt warning waits, tried again every %s: %v", id, timeoutRetry, err)
			h.warnRefused = true
		}
	}
	e.armWarn()
}

// noReceiptOf is the fact for row r of team t's sent list at now: its addressee as a handle, and
// the whole minutes since the send, at least one.
func noReceiptOf(t paths.TeamID, r state.Sent, now int64) (proto.NoReceipt, error) {
	hd, ok := proto.AgentHandle(r.To, paths.ServerName(t))
	if !ok {
		return proto.NoReceipt{}, fmt.Errorf("sent row %s's addressee %s is no agent of team %s", r.ID, r.To, t)
	}
	return proto.NoReceipt{ID: r.ID, To: hd.String(), Minutes: int(max((now-r.AtMS)/warnMinuteMS, 1)), Restart: r.Restart}, nil
}
