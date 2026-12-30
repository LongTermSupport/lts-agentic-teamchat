package hooktext

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// Plan 00002 Task 1.9: a stand-in's frame names the primary it stands in for, from a record verified
// current; every other frame is as it was.
func TestTheFrameOfAStandInNamesItsPrimary(t *testing.T) {
	alpha := team(t, "alpha")
	const me, primary, standIn = "myrepo.3+desk.podman", "myrepo.1+desk.podman", "myrepo.2+desk.podman"
	for _, c := range []struct {
		name    string
		current bool
		tm      FrameTeam
		head    string
	}{
		{
			"leading as the standby", true,
			FrameTeam{Team: alpha, Handle: me, Role: proto.RoleCoordinator, Coordinator: me, StandingFor: primary},
			"team alpha: you are " + me + ", the coordinator (coordinator: " + me + ", standing in for " + primary + ").",
		},
		{
			"a record not current", false,
			FrameTeam{Team: alpha, Handle: me, Role: proto.RoleCoordinator, Coordinator: me, StandingFor: primary},
			"team alpha: you are " + me + "; your role and the team's coordinator are not known yet: run teamchat status --team alpha.",
		},
		{
			"a worker whose coordinator is the stand-in", true,
			FrameTeam{Team: alpha, Handle: me, Role: proto.RoleWorker, Coordinator: standIn, StandingFor: primary},
			"team alpha: you are " + me + ", the worker (coordinator: " + standIn + ", standing in for " + primary + ").",
		},
		{
			"a worker whose coordinator is the primary", true,
			FrameTeam{Team: alpha, Handle: me, Role: proto.RoleWorker, Coordinator: primary},
			"team alpha: you are " + me + ", the worker (coordinator: " + primary + ").",
		},
		{
			"no stand-in", true,
			FrameTeam{Team: alpha, Handle: me, Role: proto.RoleCoordinator, Coordinator: me},
			"team alpha: you are " + me + ", the coordinator (coordinator: " + me + ").",
		},
	} {
		c.tm.Current = c.current
		got := Frame([]FrameTeam{c.tm}, state.DeliverySocket)
		if !strings.Contains(got, c.head) {
			t.Errorf("%s: the frame lacks %q:\n%s", c.name, c.head, got)
		}
	}
}
