package apply

import (
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/declare"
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
	res := w.applied(t, standbyDoc())
	team, err := declare.DecodeTeamFile(res.TeamFile)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := RunSwitch(t.Context(), w.memberDeps(nil), team, Switch{Demote: coord, Promote: other}); err != nil {
		t.Fatal(err)
	}
	return w
}

// tryApplied is a run over an approved input that may be refused.
func (w *world) tryApplied(t *testing.T, doc map[string]any) (Result, error) {
	t.Helper()
	in := input(t, doc)
	w.approve(t, in)
	return Run(t.Context(), w.deps(), in)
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

// Plan 00002 Task 1.15 (DESIGN.md section 3): the acting stand-in is not removed from `standbys`
// alone. The roster file records whom it stands in for, which an ordinary change of coordinator does
// not leave, so only a stand-in is held; nothing is written when the edit is refused.
func TestRemovingTheActingStandInFromStandbysAloneIsRefused(t *testing.T) {
	w := standIn(t)
	before, mark := w.file(t).roster, w.mark()
	_, err := w.tryApplied(t, teamDoc())
	if err == nil || !strings.Contains(err.Error(), "standing in for") {
		t.Fatalf("err %v, want a refusal naming the acting stand-in", err)
	}
	if got := w.file(t).roster; got.Coordinator != other || got.StandingFor != coord || got.Rev != before.Rev {
		t.Fatalf("roster changed: %+v", got)
	}
	if wrote := w.writes(mark); len(wrote) != 0 {
		t.Fatalf("wrote %v", wrote)
	}
}

// The way out when the primary is gone: the acting stand-in becomes the declared coordinator.
func TestTheActingStandInMayBecomeTheDeclaredCoordinator(t *testing.T) {
	w := standIn(t)
	doc := teamDoc()
	docTeam(doc)["coordinator"] = other
	res := w.applied(t, doc)
	if len(res.Roles) != 0 {
		t.Fatalf("roles %v, want none", res.Roles)
	}
	if got := w.file(t).roster; got.Coordinator != other || got.StandingFor != "" {
		t.Fatalf("acting %q, standing for %q, want the declared coordinator and no stand-in mark", got.Coordinator, got.StandingFor)
	}
}

// An ordinary change of coordinator, with no stand-in acting, is no stand-in's edit and is made.
func TestAnOrdinaryChangeOfCoordinatorIsNotHeld(t *testing.T) {
	w := newWorld(t)
	w.applied(t, teamDoc())
	w.addMember(t, coord, enrolled())
	w.addMember(t, other, enrolled())
	w.applied(t, teamDoc())
	doc := teamDoc()
	docTeam(doc)["coordinator"] = other
	w.applied(t, doc)
	if got := w.file(t).roster; got.Coordinator != other || got.StandingFor != "" {
		t.Fatalf("acting %q, standing for %q, want %q and no stand-in mark", got.Coordinator, got.StandingFor, other)
	}
}

// The stand-in's mark is the hand-back's to clear.
func TestTheHandBackClearsWhomTheStandInStoodFor(t *testing.T) {
	w := standIn(t)
	if got := w.file(t).roster.StandingFor; got != coord {
		t.Fatalf("standing for %q, want %q", got, coord)
	}
	res := w.applied(t, standbyDoc())
	team, err := declare.DecodeTeamFile(res.TeamFile)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := RunSwitch(t.Context(), w.memberDeps(nil), team, Switch{Demote: other, Promote: coord}); err != nil {
		t.Fatal(err)
	}
	if got := w.file(t).roster; got.Coordinator != coord || got.StandingFor != "" {
		t.Fatalf("acting %q, standing for %q, want the primary and no stand-in mark", got.Coordinator, got.StandingFor)
	}
}

// A third seat declared the coordinator while the stand-in stays named: the stand-in keeps acting,
// and the mark names the coordinator now declared, so a later refusal names the right seat.
func TestTheStandInMarkFollowsTheDeclaredCoordinator(t *testing.T) {
	third := "myrepo.9+desk.podman"
	w := standIn(t)
	w.srv.AddUser(third, "pw", false)
	w.addMember(t, third, enrolled())
	doc := standbyDoc()
	docTeam(doc)["coordinator"] = third
	w.applied(t, doc)
	if got := w.file(t).roster; got.Coordinator != other || got.StandingFor != third {
		t.Fatalf("acting %q, standing for %q, want the stand-in %q standing for %q", got.Coordinator, got.StandingFor, other, third)
	}
}
