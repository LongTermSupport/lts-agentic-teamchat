package engine

import "github.com/LongTermSupport/lts-agentic-teamchat/proto"

// notGiven are the messages the drop ledger lists as refused since h was taken up and not yet
// named to the session, in the ledger's order; From is the sender's user id. A message its
// sender withdrew, or a team removed, is not one. What the ledger no longer lists is dropped
// from memory.
func (h *held) notGiven() []proto.NotGiven {
	if h.store == nil {
		return nil
	}
	var out []proto.NotGiven
	listed := map[string]bool{}
	for _, d := range h.store.Dropped {
		listed[d.ID] = true
		if d.AtMS < h.sinceWall || h.delivery.notGivenTold[d.ID] || !proto.ValidEventID(d.ID) ||
			d.Reason == proto.ReasonRedacted || d.Reason == proto.ReasonRemoved {
			continue
		}
		out = append(out, proto.NotGiven{From: d.From, ID: d.ID, Reason: d.Reason})
	}
	for id := range h.delivery.notGivenTold {
		if !listed[id] {
			delete(h.delivery.notGivenTold, id)
		}
	}
	return out
}

// untold is whether h has a held fetch or a refused message yet to be told at wall.
func (h *held) untold(wall int64) bool {
	return len(h.forgeHolds(wall, true)) > 0 || len(h.notGiven()) > 0
}

// toldNotGiven marks refusals named to the session, so none is named twice.
func (d *deliveryState) toldNotGiven(ids []string) {
	if d.notGivenTold == nil {
		d.notGivenTold = map[string]bool{}
	}
	for _, id := range ids {
		d.notGivenTold[id] = true
	}
}
