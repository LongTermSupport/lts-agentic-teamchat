package statusline

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/term"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// verdictAt writes verdict.json for the run with the state, and a model when the state needs one.
func (w *world) verdictAt(st string) {
	w.t.Helper()
	v := state.Verdict{State: st, AtMS: 1}
	if st != state.VerdictUnverified {
		model := "claude-sonnet-4-5"
		v.Model = &model
	}
	if err := state.Write(w.root, w.run.Verdict(), v); err != nil {
		w.t.Fatal(err)
	}
}

// Plan 00003 Task 3.4: a verdict of below shows as a red note beside the team; ok, unverified
// and no verdict at all show nothing.
func TestVerdictBelowIsMarked(t *testing.T) {
	note := redRow("model below the floor of this role")
	for _, tc := range []struct {
		name    string
		verdict string
		marked  bool
	}{
		{"below", state.VerdictBelow, true},
		{"ok", state.VerdictOK, false},
		{"unverified", state.VerdictUnverified, false},
		{"no verdict", "", false},
	} {
		w := newWorld(t)
		w.noInner()
		w.holdLink()
		w.status(state.DesiredApplied, 0, row(t, "alpha", "repo.2", proto.RoleCoordinator))
		if tc.verdict != "" {
			w.verdictAt(tc.verdict)
		}
		code, out := w.render()
		if code != term.ExitOK {
			t.Fatalf("%s: exit %d", tc.name, code)
		}
		if got := strings.Contains(out, note); got != tc.marked {
			t.Fatalf("%s: out %q, note present %v, want %v", tc.name, out, got, tc.marked)
		}
	}
}

// A verdict file that does not read is a red note, never a pass.
func TestVerdictUnreadableIsMarked(t *testing.T) {
	w := newWorld(t)
	w.noInner()
	w.holdLink()
	w.status(state.DesiredApplied, 0, row(t, "alpha", "repo.2", proto.RoleCoordinator))
	w.write(w.run.Verdict(), "not json")
	code, out := w.render()
	if code != term.ExitOK || !strings.Contains(out, redRow("teamchat model verdict unreadable")) {
		t.Fatalf("exit %d, out %q", code, out)
	}
}
