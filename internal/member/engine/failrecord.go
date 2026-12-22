package engine

//startpath:out-file the engine's work once a team is held (delivery, sends, status, questions, reports, the state goroutine): not the add of a team, whose errors are returned to the verb that asked

import (
	"slices"

	failed "github.com/LongTermSupport/lts-agentic-teamchat/internal/failures"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// newFailures are the failed deliveries the change from old to next shows (Plan 00018): a row of
// the sent list that has reached bounced, or been stamped warned for want of a receipt, which it
// had not in old. Old is the store as held in memory, the one loaded from disk at the start, so a
// row already failed before a restart is never recorded again. A restart request is no delivery
// to a seat, and an addressee that is no agent has no seat ID to name, so neither is recorded.
// Each record is stamped nowMS; a record already kept for its item and seat is kept as it is
// when the writer adds it.
func newFailures(old, next *state.Store, nowMS int64) []failed.Record {
	var out []failed.Record
	for _, r := range next.Sent {
		if r.Restart {
			continue
		}
		prior := state.Sent{}
		if i := slices.IndexFunc(old.Sent, func(x state.Sent) bool { return x.ID == r.ID && x.To == r.To }); i >= 0 {
			prior = old.Sent[i]
		}
		h, agent := proto.AgentHandle(r.To, paths.ServerName(next.Team))
		if !agent {
			continue
		}
		switch {
		case r.State == proto.ReceiptBounced && prior.State != proto.ReceiptBounced:
			out = append(out, failureOf(next.Team, h, r.ID, failed.ReasonBounced, nowMS))
		case r.WarnedMS != 0 && prior.WarnedMS == 0:
			out = append(out, failureOf(next.Team, h, r.ID, failed.ReasonNoReceipt, nowMS))
		}
	}
	return out
}

func failureOf(team paths.TeamID, seat proto.Handle, item, reason string, nowMS int64) failed.Record {
	return failed.Record{V: failed.Version, Team: team.String(), Seat: seat.String(), Reason: reason, AtMS: nowMS, Item: item}
}
