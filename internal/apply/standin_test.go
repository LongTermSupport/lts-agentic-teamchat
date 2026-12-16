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
