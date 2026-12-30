package link

import (
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/engine"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// Plan 00002 Task 1.8c: a session is told once that it is fenced, and once, with who leads, that
// the fence is over.
func TestDiffMembershipTellsTheFence(t *testing.T) {
	a := tid(t, "alpha")
	const handle = "repo.1+site.podman"
	leading := func(fenced bool) engine.TeamRole {
		return engine.TeamRole{Team: a, Role: proto.RoleCoordinator, Handle: handle, Fenced: fenced, Current: true}
	}
	worker := engine.TeamRole{Team: a, Role: proto.RoleWorker, Handle: handle, Coordinator: coordA, Current: true}
	toldCoordinator := func(fenced bool) state.Told {
		told := toldOf(t, roles(t, "alpha", proto.RoleCoordinator), roles(t))
		if fenced {
			told.Fenced = map[paths.TeamID]bool{a: true}
		}
		return told
	}
	for _, c := range []struct {
		name   string
		told   state.Told
		now    engine.TeamRole
		want   []proto.MembershipTeam
		fenced bool
	}{
		{
			"a coordinator cut off", toldCoordinator(false), leading(true),
			[]proto.MembershipTeam{{Team: "alpha", Handle: handle, Role: proto.RoleCoordinator, Fence: proto.FenceLost, Current: true}},
			true,
		},
		{"still cut off", toldCoordinator(true), leading(true), nil, true},
		{
			"the bus back, still the coordinator", toldCoordinator(true), leading(false),
			[]proto.MembershipTeam{{Team: "alpha", Handle: handle, Role: proto.RoleCoordinator, Fence: proto.FenceBack, Current: true}},
			false,
		},
		{
			"the bus back, demoted meanwhile", toldCoordinator(true), worker,
			[]proto.MembershipTeam{{Team: "alpha", Handle: handle, Role: proto.RoleWorker, Coordinator: coordA, Was: proto.WasCoordinator, Fence: proto.FenceBack, Current: true}},
			false,
		},
		{"never cut off", toldCoordinator(false), leading(false), nil, false},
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
			if got := next.Fenced[a]; got != c.fenced {
				t.Fatalf("told fenced %t, want %t", got, c.fenced)
			}
		})
	}
}
