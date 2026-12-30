package roles_test

import (
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/roles"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// Plan 00003 Task 3.7: two facts of a role, whether a verdict of its seat is accepted and whether
// its seat holds a floor, are one definition in the role's contract, and everything that decides on
// either reads it: the health tick for the floor, and the view for the senders, which a test below
// holds equal to the roster's own sender classes. A role has to choose both.

// facts is what each role says of itself: the choice a later role must make deliberately, in this
// table of the test and in its contract.
var facts = map[roles.Role]struct{ verdictSender, holdsFloor bool }{
	roles.Coordinator:  {verdictSender: true, holdsFloor: false},
	roles.Worker:       {verdictSender: true, holdsFloor: true},
	roles.Liaison:      {verdictSender: false, holdsFloor: false},
	roles.Reviewer:     {verdictSender: false, holdsFloor: true},
	roles.Collaborator: {verdictSender: false, holdsFloor: true},
	roles.Deployer:     {verdictSender: false, holdsFloor: true},
}

func contractOf(t *testing.T, r roles.Role) roles.Contract {
	t.Helper()
	c, ok := roles.ContractOf(r)
	if !ok {
		t.Fatalf("role %q has no contract", r)
	}
	return c
}

func TestEveryRoleChoosesWhetherItsVerdictIsAcceptedAndWhetherItHoldsAFloor(t *testing.T) {
	for _, r := range roles.All {
		want, chosen := facts[r]
		if !chosen {
			t.Errorf("role %q has no row in this test: a role is added with its two facts chosen", r)
			continue
		}
		c := contractOf(t, r)
		if c.VerdictSender != want.verdictSender || c.HoldsFloor != want.holdsFloor {
			t.Errorf("role %q: contract says verdict sender %v, floor %v; want %v and %v",
				r, c.VerdictSender, c.HoldsFloor, want.verdictSender, want.holdsFloor)
		}
	}
	if len(facts) != len(roles.All) {
		t.Errorf("%d rows for %d roles: a row names a role that is none", len(facts), len(roles.All))
	}
}

// The contract's verdict sender is the roster's own class of sender, coordinator or worker, for every
// role: the roster's Sender and the contract are two spellings of one fact, and this is what fails when
// they differ, in either direction, for any role the roster accepts. A probe and a suspended seat are no
// role of the contract and are no verdict sender.
func TestTheContractsVerdictSendersAreTheRostersSenderClasses(t *testing.T) {
	const server = "host.example"
	const id = "@web.2+box.lxc:" + server
	sends := func(role string) bool {
		roster := proto.Roster{Members: map[string]proto.RosterMember{id: {Role: role}}}
		c := roster.Sender(id, server)
		return c == proto.SenderCoordinator || c == proto.SenderWorker
	}
	for _, r := range roles.All {
		if got, want := sends(string(r)), contractOf(t, r).VerdictSender; got != want {
			t.Errorf("role %q: the roster classes it as a verdict sender = %v, the contract says %v", r, got, want)
		}
	}
	for _, other := range []string{proto.RoleProbe, proto.RoleSuspended} {
		if _, isRole := roles.Parse(other); isRole {
			t.Errorf("%q is a role of the contract: this test names it as one the contract leaves out", other)
		}
		if sends(other) {
			t.Errorf("the roster classes %q as a verdict sender", other)
		}
	}
}

// The tripwire: a role that holds a floor and whose verdict is not accepted is quiet, never judged and
// never told, so it must be a role not on the wire yet. The day the roster carries such a role the test
// fails until its verdict is accepted, and the way to make it pass is to accept it, never to edit a set.
// OnWire is kept by hand in the contract and flips with the Phase 4 writers (Task 4.3 of the plan names
// that as the moment this test goes live for a role).
func TestAFloorHoldingRoleWhoseVerdictIsNotAcceptedIsNotOnTheWire(t *testing.T) {
	for _, r := range roles.All {
		c := contractOf(t, r)
		if c.HoldsFloor && !c.VerdictSender && c.OnWire {
			t.Errorf("role %q holds a floor and is on the wire, yet its verdict is not accepted: it would never be judged", r)
		}
	}
}
