package engine

import (
	"slices"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/team"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// Plan 00002 Task 1.8c: the fence of a team is told to the link with the team's role, and the
// hook view's team carries it.
func TestOnTeamsIsToldAFenceOfASeat(t *testing.T) {
	seen := &teamsSeen{}
	w := newWorldWith(t, state.DeliveryWait, func(c *Config) { c.OnTeams = seen.record }, func(*Engine) {})
	a := tid(t, "alpha")
	w.held(a)
	lead := team.Health{Role: proto.RoleCoordinator, Verified: true, StandbyDeclared: true}
	w.e.SetHealth(a, lead)
	lead.Fenced = true
	w.e.SetHealth(a, lead)
	got := seen.all()
	role := TeamRole{Team: a, Role: proto.RoleCoordinator, Handle: "repo.1+site.podman", Current: true}
	fenced := role
	fenced.Fenced = true
	want := [][]TeamRole{{}, {{Team: a, Handle: "repo.1+site.podman"}}, {role}, {fenced}}
	if len(got) != len(want) {
		t.Fatalf("told %+v", got)
	}
	for i := range want {
		if !slices.Equal(got[i], want[i]) {
			t.Fatalf("told %d: %+v, want %+v", i, got[i], want[i])
		}
	}
	if ht := w.hookView().Teams[0]; !ht.Fenced {
		t.Fatalf("the hook view's team %+v", ht)
	}
}
