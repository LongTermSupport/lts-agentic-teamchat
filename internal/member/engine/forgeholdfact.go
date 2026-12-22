package engine

//startpath:out-file the engine's work once a team is held (delivery, sends, status, questions, reports, the state goroutine): not the add of a team, whose errors are returned to the verb that asked

import (
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/records"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// refUnknown is the reference of a held fetch whose verdict this link does not hold.
const refUnknown = "-"

// unnamedSender stands for a held fetch's sender the roster cannot name, so its line still shows.
const unnamedSender = "unknown"

// noteForge keeps the reference of the forge check f, for the line that tells the item's
// addressee it is held. Memory only: a restart forgets it, and the line then says `-`.
func (d *deliveryState) noteForge(id string, f *proto.ForgeCheck) {
	if f == nil || f.Ref.Text == "" {
		return
	}
	if d.forgeRefs == nil {
		d.forgeRefs = map[string]string{}
	}
	d.forgeRefs[id] = f.Ref.Text
}

// toldForge marks held fetches told to the session, so none is told twice.
func (d *deliveryState) toldForge(ids []string) {
	if d.forgeTold == nil {
		d.forgeTold = map[string]bool{}
	}
	for _, id := range ids {
		d.forgeTold[id] = true
	}
}

// heldFetch is the fact for pending item p when it is a held fetch at wall: a ping whose forge
// check failed, waiting for its next check. From is the sender's user id.
func (h *held) heldFetch(p state.Pending, wall int64) (proto.ForgeHold, bool) {
	if p.Handed != nil || p.ForgeUntil == 0 || p.NotBefore <= wall || wall >= p.ForgeUntil {
		return proto.ForgeHold{}, false
	}
	ref, ok := h.delivery.forgeRefs[p.ID]
	if !ok {
		ref = refUnknown
	}
	return proto.ForgeHold{From: p.From, ID: p.ID, Ref: ref, Cause: p.ForgeCause, UntilMS: p.ForgeUntil}, true
}

// forgeHolds are h's held fetches at wall, in the store's order; the untold only when untold is
// set. What the store does not hold as a held item is dropped from memory.
func (h *held) forgeHolds(wall int64, untold bool) []proto.ForgeHold {
	var out []proto.ForgeHold
	live := map[string]bool{}
	for _, p := range h.store.Pending {
		if p.ForgeUntil != 0 {
			live[p.ID] = true
		}
		if f, ok := h.heldFetch(p, wall); ok && (!untold || !h.delivery.forgeTold[p.ID]) {
			out = append(out, f)
		}
	}
	for id := range h.delivery.forgeRefs {
		if !live[id] {
			delete(h.delivery.forgeRefs, id)
		}
	}
	for id := range h.delivery.forgeTold {
		if !live[id] {
			delete(h.delivery.forgeTold, id)
		}
	}
	for id := range h.delivery.forgeUnshown {
		if !live[id] {
			delete(h.delivery.forgeUnshown, id)
		}
	}
	return out
}

// forgeHeldRecord is hold as the record a recv or inbox prints, its sender named by n.
func forgeHeldRecord(t paths.TeamID, hold proto.ForgeHold, n namer) records.ForgeHeld {
	return records.ForgeHeld{
		Team: t, ID: hold.ID, From: n.name(hold.From), Ref: hold.Ref,
		Cause: hold.Cause, CauseText: proto.ForgeCauseText(hold.Cause), UntilMS: hold.UntilMS,
	}
}

// forgeRecords are the forge-held records a recv that handed something else carries: each team's
// held fetches not yet told, in team order. ids are the items they name, by team, for the ack to
// mark told once the records arrived.
func (e *Engine) forgeRecords(p plan, names map[paths.TeamID]namer) ([]records.Record, map[paths.TeamID][]string) {
	var (
		recs []records.Record
		ids  = map[paths.TeamID][]string{}
	)
	wall := e.cfg.Clock.WallMS()
	for _, id := range e.order() {
		h := e.teams[id]
		if _, ok := p.teams[id]; !ok || !eligible(h, nil) {
			continue
		}
		for _, hold := range h.forgeHolds(wall, true) {
			recs = append(recs, forgeHeldRecord(id, hold, names[id]))
			ids[id] = append(ids[id], hold.ID)
		}
	}
	return recs, ids
}

// toldByRecv marks the held fetches a recv's records named as told, for each team still held.
func (e *Engine) toldByRecv(ids map[paths.TeamID][]string) {
	for id, told := range ids {
		if h := e.teams[id]; h != nil {
			h.delivery.toldForge(told)
		}
	}
}
