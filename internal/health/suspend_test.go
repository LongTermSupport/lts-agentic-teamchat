package health

import (
	"slices"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/roles"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

func word(s string) *string { return &s }

// Plan 00003 Task 3.3 unit 2: which seats the tick marks suspended. A seat is marked only when its
// report says its model is below the floor of its role. A null verdict means the launch has no floor
// or the keeper has not judged yet, and decides nothing; so do unverified, ok and a word the
// decision does not know. A coordinator is never demoted by it, and a seat already suspended, a
// probe or a seat the roster does not name is not marked again or at all. The suspension is
// written by the one role writer (unit 3), never by this decision.
func TestSeatsToSuspend(t *testing.T) {
	cases := []struct {
		name  string
		seats []SeatFacts
		want  []string
	}{
		{"no seats", nil, nil},
		{"a worker below its floor", []SeatFacts{{"w1", proto.RoleWorker, word(state.VerdictBelow)}}, []string{"w1"}},
		{"a reviewer, a collaborator and a deployer below", []SeatFacts{
			{"r1", proto.RoleReviewer, word(state.VerdictBelow)},
			{"c1", proto.RoleCollaborator, word(state.VerdictBelow)},
			{"d1", proto.RoleDeployer, word(state.VerdictBelow)},
		}, []string{"c1", "d1", "r1"}},
		{"no verdict: no floor or not yet judged", []SeatFacts{{"w1", proto.RoleWorker, nil}}, nil},
		{"unverified", []SeatFacts{{"w1", proto.RoleWorker, word(state.VerdictUnverified)}}, nil},
		{"ok", []SeatFacts{{"w1", proto.RoleWorker, word(state.VerdictOK)}}, nil},
		{"a word the decision does not know", []SeatFacts{{"w1", proto.RoleWorker, word("SECRET")}}, nil},
		{"an empty word", []SeatFacts{{"w1", proto.RoleWorker, word("")}}, nil},
		{"a coordinator below its floor", []SeatFacts{{"c1", proto.RoleCoordinator, word(state.VerdictBelow)}}, nil},
		{"a seat already suspended", []SeatFacts{{"w1", proto.RoleSuspended, word(state.VerdictBelow)}}, nil},
		{"a probe", []SeatFacts{{"p1", proto.RoleProbe, word(state.VerdictBelow)}}, nil},
		{"a role the decision does not know", []SeatFacts{{"x1", "SECRET", word(state.VerdictBelow)}}, nil},
		{"only the below seats of a mixed team", []SeatFacts{
			{"w2", proto.RoleWorker, word(state.VerdictBelow)},
			{"w1", proto.RoleWorker, word(state.VerdictOK)},
			{"c1", proto.RoleCoordinator, word(state.VerdictBelow)},
			{"w3", proto.RoleWorker, word(state.VerdictBelow)},
		}, []string{"w2", "w3"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := SeatsToSuspend(c.seats)
			if !slices.Equal(got, c.want) {
				t.Errorf("SeatsToSuspend = %v, want %v", got, c.want)
			}
		})
	}
}

// The decision changes none of its input and gives the same answer for the same facts.
func TestSeatsToSuspendChangesNothingAndIsStable(t *testing.T) {
	seats := []SeatFacts{{"w2", proto.RoleWorker, word(state.VerdictBelow)}, {"w1", proto.RoleWorker, word(state.VerdictBelow)}}
	first := SeatsToSuspend(seats)
	if seats[0].Handle != "w2" || seats[1].Handle != "w1" {
		t.Fatalf("the decision reordered its input: %v", seats)
	}
	if again := SeatsToSuspend(seats); !slices.Equal(first, again) || !slices.Equal(first, []string{"w1", "w2"}) {
		t.Errorf("first %v, again %v", first, again)
	}
}

// Every role of the closed set is either one that holds a floor or named here as exempt, so a role
// added to the set cannot be silently never suspended: this test fails until the decision names it.
func TestEveryRoleIsEitherSuspendableOrNamedExempt(t *testing.T) {
	holds := []roles.Role{roles.Worker, roles.Reviewer, roles.Collaborator, roles.Deployer}
	exempt := []roles.Role{roles.Coordinator, roles.Liaison}
	for _, r := range roles.All {
		switch {
		case slices.Contains(holds, r):
			if !holdsAFloor(string(r)) {
				t.Errorf("role %s holds a floor but the decision never suspends it", r)
			}
		case slices.Contains(exempt, r):
			if holdsAFloor(string(r)) {
				t.Errorf("role %s is exempt but the decision suspends it", r)
			}
		default:
			t.Errorf("role %s is neither suspendable nor named exempt: decide which in suspend.go and here", r)
		}
	}
	for _, r := range []string{proto.RoleProbe, proto.RoleSuspended, ""} {
		if holdsAFloor(r) {
			t.Errorf("%q is suspended by the decision", r)
		}
	}
}
