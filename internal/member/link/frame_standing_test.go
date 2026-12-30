package link

import (
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/engine"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// Plan 00002 Task 1.9: the frame's team block carries whom the seat stands in for, from the view of
// the engine, so the stand-in's frame names the primary.
func TestTheFrameCarriesWhomASeatStandsInFor(t *testing.T) {
	const me, primary = "repo.3+desk.podman", "repo.1+desk.podman"
	v := engine.HookView{Teams: []engine.HookTeam{
		{Team: tid(t, "alpha"), Handle: me, Role: proto.RoleCoordinator, Coordinator: me, StandingFor: primary, Current: true},
		{Team: tid(t, "beta"), Handle: me, Role: proto.RoleWorker, Coordinator: primary, Current: true},
	}}
	got := frameTeams(v)
	if len(got) != 2 || got[0].StandingFor != primary || got[1].StandingFor != "" {
		t.Fatalf("frame teams %+v, want the first to stand in for %s and the second for none", got, primary)
	}
}
