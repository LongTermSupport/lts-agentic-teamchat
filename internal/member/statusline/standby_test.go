package statusline

import (
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/term"
	"github.com/LongTermSupport/lts-agentic-teamchat/duty"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/colour"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// dutyRow is a status row with the duty its seat has in the team.
func dutyRow(t *testing.T, team, member, role string, d duty.Duty) state.StatusTeam {
	t.Helper()
	r := row(t, team, member, role)
	r.Duty = &d
	return r
}

// Plan 00002 Task 1.9: a standby shows (s); the standby leading in the primary's place shows (c)
// and "standing in"; the primary that a stand-in has replaced shows (w) and "away". A coordinator
// or a worker that is what its duty says shows no mark.
func TestPieceFormsOfAStandbyAndThePrimary(t *testing.T) {
	w := newWorld(t)
	w.noInner()
	w.holdLink()
	w.status(state.DesiredApplied, 0,
		dutyRow(t, "alpha", "desk.2", proto.RoleWorker, duty.Standby),
		dutyRow(t, "beta", "desk.3", proto.RoleCoordinator, duty.Standby),
		dutyRow(t, "gamma", "desk.1", proto.RoleWorker, duty.Coordinator),
		dutyRow(t, "delta", "desk.4", proto.RoleCoordinator, duty.Coordinator),
		dutyRow(t, "omega", "desk.5", proto.RoleWorker, duty.Worker),
	)
	code, out := w.render()
	want := span(colour.Auto("alpha"), "👥 alpha: desk.2 (s),") + " " +
		span(colour.Auto("beta"), "beta: desk.3 (c) (standing in),") + " " +
		span(colour.Auto("gamma"), "gamma: desk.1 (w) (away),") + " " +
		span(colour.Auto("delta"), "delta: desk.4 (c),") + " " +
		span(colour.Auto("omega"), "omega: desk.5 (w)") + "\n"
	if code != term.ExitOK || out != want {
		t.Fatalf("exit %d, out %q, want %q", code, out, want)
	}
}
