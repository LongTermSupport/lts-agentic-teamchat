package link

import (
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/engine"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// Plan 00002 Task 1.8a: a session is told it stands in, that the primary is returning, that its
// time standing in is over and that it no longer leads, each once, from what it was told before.
func TestDiffMembershipTellsStandingIn(t *testing.T) {
	a := tid(t, "alpha")
	const primary = "repo.2+host.podman"
	leading := func(standingFor string, returning bool) engine.TeamRole {
		return engine.TeamRole{Team: a, Role: proto.RoleCoordinator, Handle: "repo.1+site.podman", StandingFor: standingFor, Returning: returning, Current: true}
	}
	worker := engine.TeamRole{Team: a, Role: proto.RoleWorker, Handle: "repo.1+site.podman", Coordinator: coordA, Current: true}
	toldCoordinator := func(standing *state.ToldStanding) state.Told {
		told := toldOf(t, roles(t, "alpha", proto.RoleCoordinator), roles(t))
		if standing != nil {
			told.Standing = map[paths.TeamID]state.ToldStanding{a: *standing}
		}
		return told
	}
	for _, c := range []struct {
		name     string
		told     state.Told
		now      engine.TeamRole
		want     []proto.MembershipTeam
		standing state.ToldStanding
	}{
		{
			"a worker made a stand-in", toldOf(t, roles(t, "alpha", proto.RoleWorker), roles(t, "alpha", coordA)), leading(primary, false),
			[]proto.MembershipTeam{{Team: "alpha", Handle: "repo.1+site.podman", Role: proto.RoleCoordinator, StandingFor: primary, Current: true}},
			state.ToldStanding{For: primary},
		},
		{
			"a coordinator who now stands in", toldCoordinator(nil), leading(primary, false),
			[]proto.MembershipTeam{{Team: "alpha", Handle: "repo.1+site.podman", Role: proto.RoleCoordinator, StandingFor: primary, Current: true}},
			state.ToldStanding{For: primary},
		},
		{
			"the primary returning", toldCoordinator(&state.ToldStanding{For: primary}), leading(primary, true),
			[]proto.MembershipTeam{{Team: "alpha", Handle: "repo.1+site.podman", Role: proto.RoleCoordinator, StandingFor: primary, Returning: true, Current: true}},
			state.ToldStanding{For: primary, Returning: true},
		},
		{
			"the stand-in's time over", toldCoordinator(&state.ToldStanding{For: primary, Returning: true}), worker,
			[]proto.MembershipTeam{{Team: "alpha", Handle: "repo.1+site.podman", Role: proto.RoleWorker, Coordinator: coordA, Was: proto.WasStandingIn, Current: true}},
			state.ToldStanding{},
		},
		{
			"a coordinator who no longer leads", toldCoordinator(nil), worker,
			[]proto.MembershipTeam{{Team: "alpha", Handle: "repo.1+site.podman", Role: proto.RoleWorker, Coordinator: coordA, Was: proto.WasCoordinator, Current: true}},
			state.ToldStanding{},
		},
		{
			"a stand-in that is the coordinator itself now", toldCoordinator(&state.ToldStanding{For: primary}), leading("", false),
			[]proto.MembershipTeam{{Team: "alpha", Handle: "repo.1+site.podman", Role: proto.RoleCoordinator, Current: true}},
			state.ToldStanding{},
		},
		{
			"nothing changed while standing in", toldCoordinator(&state.ToldStanding{For: primary, Returning: true}), leading(primary, true), nil,
			state.ToldStanding{For: primary, Returning: true},
		},
		{"nothing changed", toldCoordinator(nil), leading("", false), nil, state.ToldStanding{}},
	} {
		t.Run(c.name, func(t *testing.T) {
			m, next, notice := diffMembership(c.told, []engine.TeamRole{c.now}, nil)
			if notice != (len(c.want) > 0) || len(m.Roles) != len(c.want) {
				t.Fatalf("notice %t, roles %+v, want %+v", notice, m.Roles, c.want)
			}
			for i := range c.want {
				if m.Roles[i] != c.want[i] {
					t.Fatalf("role %d: %+v, want %+v", i, m.Roles[i], c.want[i])
				}
			}
			if got := next.Standing[a]; got != c.standing {
				t.Fatalf("told standing %+v, want %+v", got, c.standing)
			}
		})
	}
}
