package health

import (
	"slices"

	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// SeatFacts is what the decision to suspend reads of one seat of the roster: its handle, its role
// as the roster spells it, and the model verdict of its report. A nil verdict is a launch with no
// floor or one the keeper has not judged yet.
type SeatFacts struct {
	Handle  string
	Role    string
	Verdict *string
}

// SeatsToSuspend is the handles, in order, of the seats the tick marks suspended (Plan 00003
// Task 3.3): those of a role that holds a floor whose report says the model is below it. A nil
// verdict, unverified, ok and a word not known decide nothing; the coordinator, the liaison, a
// probe, a seat already suspended and a role not known are never marked. It writes nothing and changes none of
// its input: the suspension is written through the one role writer.
func SeatsToSuspend(seats []SeatFacts) []string {
	var out []string
	for _, s := range seats {
		if s.Verdict == nil || *s.Verdict != state.VerdictBelow || !holdsAFloor(s.Role) {
			continue
		}
		out = append(out, s.Handle)
	}
	slices.Sort(out)
	return out
}

// holdsAFloor is whether a seat of this role is demoted for a model below its floor.
func holdsAFloor(role string) bool {
	switch role {
	case proto.RoleWorker, proto.RoleReviewer, proto.RoleCollaborator, proto.RoleDeployer:
		return true
	}
	return false
}
