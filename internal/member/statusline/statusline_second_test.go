package statusline

import (
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/term"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/colour"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// statusSecond writes status.json with a refused second Claude Code and one team, written now.
func (w *world) statusSecond(second *state.StatusSecondClaude, teams ...state.StatusTeam) {
	w.t.Helper()
	id, err := paths.ParseRunID(runID)
	if err != nil {
		w.t.Fatal(err)
	}
	st := state.Status{Run: id, WrittenMS: wall0, Desired: state.DesiredApplied, Teams: teams, SecondClaude: second}
	if err := state.Write(w.root, w.run.Status(), st); err != nil {
		w.t.Fatal(err)
	}
}

// A refused second Claude Code is a red note beside the team's piece (issue 183): the seat is
// healthy, so the note says what the user must know, and when the first Claude Code has ended it
// says what to do, which is a new run.
func TestARefusedSecondClaudeIsARedNote(t *testing.T) {
	piece := span(colour.Auto("alpha"), "👥 alpha: fedora-desktop.2 (c)")
	for _, tc := range []struct {
		name   string
		second *state.StatusSecondClaude
		want   string
	}{
		{"none", nil, piece},
		{
			"first alive", &state.StatusSecondClaude{PID: 5151, AtMS: wall0, Count: 3},
			piece + " " + redRow("teamchat second Claude Code refused (pid 5151, at least 3 times): only the first conversation receives deliveries"),
		},
		{
			"first gone", &state.StatusSecondClaude{PID: 5151, AtMS: wall0, Count: 3, FirstGone: true},
			piece + " " + redRow("teamchat second Claude Code refused (pid 5151) and the first has ended: start a new run"),
		},
	} {
		w := newWorld(t)
		w.noInner()
		w.holdLink()
		w.statusSecond(tc.second, row(t, "alpha", "fedora-desktop.2", proto.RoleCoordinator))
		code, out := w.render()
		if want := tc.want + "\n"; code != term.ExitOK || out != want {
			t.Fatalf("%s: exit %d, out %q, want %q", tc.name, code, out, want)
		}
	}
}
