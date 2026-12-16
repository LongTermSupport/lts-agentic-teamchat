package apply

import (
	"slices"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// Plan 00002 Task 1.4: one function converges the roster's acting coordinator. With a standby
// declared, the acting seat is not always the declared coordinator, so an apply run keeps a
// stand-in that is still declared, hands back a stand-in that no longer is, and never starts a
// switch on its own: only the health tick (Task 1.5) chooses who acts.

func standbyDoc() map[string]any {
	doc := teamDoc()
	docTeam(doc)["standbys"] = []any{other}
	return doc
}

// standIn is a team applied with coord acting, whose roster file then names other as the acting
// coordinator, as the tick's switch leaves it.
func standIn(t *testing.T) *world {
	t.Helper()
	w := newWorld(t)
	w.applied(t, teamDoc())
	w.addMember(t, coord, enrolled())
	w.addMember(t, other, enrolled())
	w.applied(t, standbyDoc())
	s := w.file(t)
	s.roster.Coordinator = other
	if err := s.saveRoster(); err != nil {
		t.Fatal(err)
	}
	return w
}

func TestADeclaredStandbyIsNotPromotedWhileThePrimaryActs(t *testing.T) {
	w := newWorld(t)
	w.applied(t, teamDoc())
	w.addMember(t, coord, enrolled())
	w.addMember(t, other, enrolled())
	w.applied(t, teamDoc())
	res := w.applied(t, standbyDoc())
	if len(res.Roles) != 0 || w.file(t).roster.Coordinator != coord {
		t.Fatalf("roles %v, acting %q, want none and %q", res.Roles, w.file(t).roster.Coordinator, coord)
	}
}

func TestAnApplyKeepsAStandInWhileItIsDeclared(t *testing.T) {
	w := standIn(t)
	res := w.applied(t, standbyDoc())
	if len(res.Roles) != 0 {
		t.Fatalf("roles %v, want none", res.Roles)
	}
	s := w.file(t)
	if s.roster.Coordinator != other || s.roster.CoordinatorWanted != "" {
		t.Fatalf("acting %q, wanted %q, want the stand-in %q", s.roster.Coordinator, s.roster.CoordinatorWanted, other)
	}
	r := w.roster(t, s.rooms, user(other))
	if r.Members[user(other)].Role != proto.RoleCoordinator || r.Members[user(coord)].Role != proto.RoleWorker {
		t.Fatalf("roster event roles: %q and %q", r.Members[user(other)].Role, r.Members[user(coord)].Role)
	}
}

// recorded is a team with a standby declared, coord acting, and a switch to other recorded in the
// roster's pending record at step, as the health tick leaves it before it writes any part of the
// switch; acting is the roster's acting coordinator at the crash point the step stands for.
func recorded(t *testing.T, step, acting string) *world {
	t.Helper()
	w := newWorld(t)
	w.applied(t, teamDoc())
	w.addMember(t, coord, enrolled())
	w.addMember(t, other, enrolled())
	w.applied(t, standbyDoc())
	s := w.file(t)
	s.roster.Coordinator = acting
	s.roster.Pending = &Pending{Op: OpFailoverSwitch, Step: step, SinceMS: 5, Switch: &Switch{Demote: coord, Promote: other}}
	if err := s.saveRoster(); err != nil {
		t.Fatal(err)
	}
	return w
}

func TestAnApplyFinishesARecordedSwitchWithNoNewReading(t *testing.T) {
	w := recorded(t, "record", coord)
	res := w.applied(t, standbyDoc())
	if !slices.Equal(res.Roles, []RoleChange{{coord, RoleDemoted}, {other, RolePromoted}}) {
		t.Fatalf("roles %v", res.Roles)
	}
	s := w.file(t)
	if s.roster.Coordinator != other || s.roster.Pending != nil {
		t.Fatalf("acting %q, pending %+v, want %q and none", s.roster.Coordinator, s.roster.Pending, other)
	}
	r := w.roster(t, s.rooms, user(other))
	if r.Members[user(other)].Role != proto.RoleCoordinator || r.Members[user(coord)].Role != proto.RoleWorker {
		t.Fatalf("roster event roles: %q and %q", r.Members[user(other)].Role, r.Members[user(coord)].Role)
	}
}

// A crash between the demotion and the promotion leaves no acting seat and a role step recorded:
// the next run finishes the demotion's rooms and notice, then makes the promotion.
func TestAnApplyFinishesASwitchThatStoppedAfterTheDemotion(t *testing.T) {
	w := recorded(t, StepRole+" "+RoleDemoted+" "+coord, "")
	res := w.applied(t, standbyDoc())
	if got := w.file(t).roster; got.Coordinator != other || got.Pending != nil {
		t.Fatalf("acting %q, pending %+v, want %q and none (roles %v)", got.Coordinator, got.Pending, other, res.Roles)
	}
	if !slices.Contains(res.Roles, RoleChange{other, RolePromoted}) {
		t.Fatalf("roles %v, want the promotion of %s", res.Roles, other)
	}
}

// A switch recorded to a seat the declaration no longer names a standby is not made: the record is
// dropped and the run converges to the declared coordinator.
func TestARecordedSwitchToASeatNoLongerDeclaredIsDropped(t *testing.T) {
	w := recorded(t, "record", coord)
	res := w.applied(t, teamDoc())
	if len(res.Roles) != 0 {
		t.Fatalf("roles %v, want none", res.Roles)
	}
	if got := w.file(t).roster; got.Coordinator != coord || got.Pending != nil {
		t.Fatalf("acting %q, pending %+v, want %q and none", got.Coordinator, got.Pending, coord)
	}
}

func TestAStandInThatIsNoLongerDeclaredHandsBack(t *testing.T) {
	w := standIn(t)
	res := w.applied(t, teamDoc())
	if !slices.Equal(res.Roles, []RoleChange{{other, RoleDemoted}, {coord, RolePromoted}}) {
		t.Fatalf("roles %v", res.Roles)
	}
	if got := w.file(t).roster.Coordinator; got != coord {
		t.Fatalf("acting %q, want %q", got, coord)
	}
}
