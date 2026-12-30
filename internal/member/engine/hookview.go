package engine

import (
	"context"
	"maps"
	"slices"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/hooktext"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/records"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/team"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// HookView is what the link answers the hooks from (HK1, HK2), read on the state goroutine
// from memory alone, so no hook op waits on the network. Live is delivery live and not
// stalled (15a major 4); Waiting is a wait request running now; Desired is the desired
// membership's last read, and Refused the adds the keeper refused.
type HookView struct {
	Teams                  []HookTeam
	Delivery               string
	Live, Stalled, Waiting bool
	Desired                state.ReportDesired
	Refused                []paths.TeamID
}

// HookTeam is one held team for the hooks: the session's handle and role in it, the
// coordinator's handle and the description ("" for none), whether those are current (as
// TeamRole's), the pending items the socket will not push (NotPushed, by event id, and their
// Counts by kind), how many of them are held as missing, and the team's health.
type HookTeam struct {
	Team                                   paths.TeamID
	Handle, Role, Coordinator, Description string
	Counts                                 hooktext.Counts
	NotPushed                              []string
	Missing                                int64
	Failed                                 *string
	Down                                   bool
	Current                                bool
	// StandingFor and Returning are the TeamRole's: whom the team's coordinator stands in for and
	// whether that primary is returning.
	StandingFor string
	Returning   bool
	// Fenced is the TeamRole's: the seat's sync has failed past proto.FenceAfter while it leads.
	Fenced bool
	// Uncounted are the own questions posts not counted whose hook line is owed (QX3), oldest
	// first, after UncountedUnknown more whose numbers this link does not know (a restart).
	Uncounted        []proto.Dropped
	UncountedUnknown int64
	// Handover is whether QX1's ready line is owed now: a promotion's build owes it, and it is
	// given only once the questions room is ready (its index at the head).
	Handover bool
	// LiaisonActive is whether the team's verified roster has a liaison that is not parked.
	LiaisonActive bool
	// RoomSeat is whether this seat is the team's comms room seat (Plan 00024 Task 1.6).
	RoomSeat bool
	// RoomSeatLocked is whether the tool guard locks the seat: its bundle is a room seat's, or
	// the roster names it.
	RoomSeatLocked bool
}

// TeamRole is one held team as the membership notice names it (DV6); Role is "" until the
// team's verification has told it. Current is whether Role and Coordinator come from a team
// record verified current (issue 192): Health.Verified, a verification of a team not stopped
// since. A team that cannot reach its server keeps its last verification current; a stopped
// one (untrusted, its token refused), and one restarted after a stop and not verified again,
// does not, whatever Health still holds. Down is whether the team cannot reach its server: the
// notice ignores it for a team already told, so a network blip makes no noise, but a team the
// frame called not known yet is told only once its server answers.
type TeamRole struct {
	Team                                   paths.TeamID
	Role, Handle, Coordinator, Description string
	// StandingFor is the declared primary's handle when the team's coordinator leads as its
	// standby, and Returning that the primary is returning (Plan 00002 Tasks 1.8a, 1.9b); the
	// membership notice tells it to the coordinator only.
	StandingFor   string
	Returning     bool
	Current, Down bool
	// Fenced is whether the seat leads on a team that declares a standby and its sync has failed
	// for proto.FenceAfter (Plan 00002 Task 1.8c).
	Fenced bool
	// RoomSeat is whether this seat is the team's comms room seat (Plan 00024 Task 1.6).
	RoomSeat bool
}

// hookState is what the engine keeps for the hooks: the desired membership's last read, the
// held teams last told to OnTeams, and how many wait requests run.
type hookState struct {
	desired   state.ReportDesired
	teams     []TeamRole
	teamsTold bool
}

// HookView is the hooks' view of the session now.
func (e *Engine) HookView(ctx context.Context) (HookView, error) {
	var v HookView
	err := e.do(ctx, func() { v = e.hookViewLocked() })
	return v, err
}

// HookViewWith takes a hook's session facts (as SetSession) and answers the view they make, in
// one turn of the state goroutine. Failed, the facts are not taken: the link owes them to its
// own retry on the run context, which never depends on a hook's deadline (issue 73).
func (e *Engine) HookViewWith(ctx context.Context, f SessionFacts) (HookView, error) {
	var v HookView
	err := e.do(ctx, func() {
		e.takeSession(f)
		v = e.hookViewLocked()
	})
	return v, err
}

func (e *Engine) hookViewLocked() HookView {
	v := HookView{
		Delivery: e.cfg.Delivery, Stalled: e.stall.stalled, Waiting: e.waits.Load() > 0,
		Desired: e.hooks.desired, Refused: slices.SortedFunc(maps.Keys(e.refused), compareTeams),
	}
	if v.Desired.State == "" {
		v.Desired.State = state.DesiredApplied
	}
	v.Live = e.liveLocked() && !v.Stalled
	for _, id := range e.order() {
		h := e.teams[id]
		if h.removed {
			continue
		}
		v.Teams = append(v.Teams, hookTeam(h, v.Live))
	}
	return v
}

// hookTeam is h for the hooks; live is whether the socket pushes what is not held.
func hookTeam(h *held, live bool) HookTeam {
	r := teamRole(h)
	ht := HookTeam{
		Team: h.id, Handle: r.Handle, Role: r.Role, Coordinator: r.Coordinator, Description: r.Description, Current: r.Current,
		Down: h.health.Down, LiaisonActive: liaisonActive(h), StandingFor: r.StandingFor, Returning: r.Returning, Fenced: r.Fenced,
		RoomSeat: r.RoomSeat, RoomSeatLocked: r.RoomSeat || h.kind() == proto.KindRoomSeat,
	}
	if f, ok := failures[h.health.Stopped]; ok {
		ht.Failed = &f
	}
	if h.store == nil {
		return ht
	}
	ht.Uncounted, ht.UncountedUnknown = h.owedUncounted()
	ht.Handover = h.store.Outbox.QuestionsHandover && h.health.Questions.State == team.QuestionsReady
	for _, p := range h.store.Pending {
		if p.Handed != nil || !p.Held && live {
			continue
		}
		ht.NotPushed = append(ht.NotPushed, p.ID)
		count(&ht.Counts, p.Item)
		if p.Held {
			ht.Missing++
		}
	}
	return ht
}

// liaisonActive is whether h's verified roster has a liaison that is not parked, read from the
// roster as it is now, never cached (Plan 00004 Task 4.3). A team with no verified roster has none.
func liaisonActive(h *held) bool {
	if h.team == nil {
		return false
	}
	roster, verified := h.team.Notices().Roster()
	if !verified {
		return false
	}
	_, active := roster.Liaison()
	return active
}

// owedUncounted are the uncounted posts whose line is owed (the store's count above `said`): the
// newest of them this link folded, by number, and how many older ones it holds no number for.
func (h *held) owedUncounted() ([]proto.Dropped, int64) {
	u := h.store.Outbox.QuestionsUncounted
	owed := u.Count - u.Said
	known := h.uncounted[max(0, int64(len(h.uncounted))-owed):]
	return slices.Clone(known), owed - int64(len(known))
}

// UncountedSaid records n owed uncounted lines of team id told (QX3): `said` raised in one store
// write, and the numbers no longer owed forgotten, so a restart neither repeats nor loses one.
func (e *Engine) UncountedSaid(ctx context.Context, id paths.TeamID, n int64) error {
	var out error
	err := e.do(ctx, func() {
		out = e.changeLocked(id, func(_ *held, s *state.Store) (bool, error) {
			u := &s.Outbox.QuestionsUncounted
			u.Said = min(u.Count, u.Said+n)
			return true, nil
		})
		if out != nil {
			return
		}
		h := e.teams[id]
		u := h.store.Outbox.QuestionsUncounted
		h.uncounted = h.uncounted[max(0, int64(len(h.uncounted))-(u.Count-u.Said)):]
	})
	if err != nil {
		return err
	}
	return out
}

// HandoverSaid records team id's ready line told (QX1): `questions_handover` cleared in one store
// write, so a restart neither repeats it nor loses it.
func (e *Engine) HandoverSaid(ctx context.Context, id paths.TeamID) error {
	var out error
	err := e.do(ctx, func() {
		out = e.changeLocked(id, func(_ *held, s *state.Store) (bool, error) {
			if !s.Outbox.QuestionsHandover {
				return false, nil
			}
			s.Outbox.QuestionsHandover = false
			return true, nil
		})
	})
	if err != nil {
		return err
	}
	return out
}

// count adds one item of kind to c.
func count(c *hooktext.Counts, kind string) {
	c.Total++
	switch kind {
	case records.KindHuman:
		c.Humans++
	case records.KindPeer:
		c.Agents++
	case records.KindPing:
		c.Pings++
	case records.KindNotice:
		c.Notices++
	case records.KindTimeout:
		c.Timeouts++
	}
}

func teamRole(h *held) TeamRole {
	r := TeamRole{Team: h.id, Role: h.health.Role, Handle: h.handle(), Down: h.health.Down, Current: h.health.Verified && h.health.Role != "" && h.health.Stopped == ""}
	if h.health.Coordinator != nil {
		r.Coordinator = *h.health.Coordinator
	}
	if h.health.Description != nil {
		r.Description = *h.health.Description
	}
	if h.health.StandingFor != nil {
		r.StandingFor, r.Returning = *h.health.StandingFor, h.health.Returning
	}
	r.Fenced = h.health.Fenced
	r.RoomSeat = roomSeat(h)
	return r
}

// roomSeat is whether the team's verified roster names this seat its comms room seat. The bundle's kind
// is not asked: it is a file, and the frame that tells the seat what to do takes the server's word.
func roomSeat(h *held) bool {
	if h.team == nil {
		return false
	}
	roster, verified := h.team.Notices().Roster()
	return verified && roster.Comms.RoomSeat != "" && roster.Comms.RoomSeat == h.userID
}

// tellTeams tells OnTeams the held teams when they differ from the last told; on the state
// goroutine, from publish.
func (e *Engine) tellTeams() {
	if e.cfg.OnTeams == nil {
		return
	}
	teams := []TeamRole{}
	for _, id := range e.order() {
		if h := e.teams[id]; !h.removed {
			teams = append(teams, teamRole(h))
		}
	}
	if e.hooks.teamsTold && slices.Equal(teams, e.hooks.teams) {
		return
	}
	e.hooks.teams, e.hooks.teamsTold = teams, true
	e.cfg.OnTeams(slices.Clone(teams))
}

// SetUnusable takes session.json's hook-stdin count (15a major 3) and its last unusable hook
// input (issue 394), which the link records, for status.json and status; the render count is
// the engine's own and is not taken.
func (e *Engine) SetUnusable(ctx context.Context, u state.Unusable) error {
	return e.do(ctx, func() {
		e.unusable.HookStdin, e.unusable.HookLast = u.HookStdin, u.HookLast
		e.publish()
	})
}

// SetSecondClaude takes the second Claude Code the link last refused (issue 183), which the link
// records in session.json, for status.json and status; each telling replaces the last.
func (e *Engine) SetSecondClaude(ctx context.Context, r state.RefusedClaude) error {
	return e.do(ctx, func() {
		e.second = &r
		e.publish()
	})
}

// secondShown is the refused second Claude Code as status shows it, nil for none, with whether
// the run's own Claude Code is gone asked now.
func (e *Engine) secondShown() *state.StatusSecondClaude {
	if e.second == nil {
		return nil
	}
	gone := e.cfg.FirstClaudeGone != nil && e.cfg.FirstClaudeGone()
	return &state.StatusSecondClaude{PID: e.second.PID, AtMS: e.second.AtMS, Count: e.second.Count, FirstGone: gone}
}

// runningWait counts a wait request until the func it returns is called.
func (e *Engine) runningWait() func() {
	e.waits.Add(1)
	return func() { e.waits.Add(-1) }
}
