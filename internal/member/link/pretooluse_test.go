package link

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/team"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/toolguard"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/wire"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// preToolUse is the answer to a pre-tool-use op for tool and command.
func (w *linkWorld) preToolUse(tool, command string) string {
	w.t.Helper()
	a := wire.HookArgs{Payload: wire.PayloadOK, Tool: &tool}
	if command != "" {
		a.Command = &command
	}
	return w.hookWith(wire.OpHookPreToolUse, a)
}

// seatAs holds team a with the seat in role and, when liaison is set, a liaison on its roster.
func seatAs(w *linkWorld, a paths.TeamID, role string, liaison bool) {
	w.t.Helper()
	w.link().eng.SetHealth(a, team.Health{Role: role, Verified: true})
	r := proto.Roster{Members: map[string]proto.RosterMember{}}
	if liaison {
		r.Members[agent(a)+"-liaison"] = proto.RosterMember{Role: proto.RoleLiaison, HumanText: true}
	}
	w.team(a).notices.setRoster(r)
}

const denyPrefix = `{"hookSpecificOutput":{"hookEventName":"PreToolUse","permissionDecision":"deny","permissionDecisionReason":`

// Plan 00004 Tasks 4.1 to 4.3: the pre-tool-use op answers from the seat's role and the team's
// roster as they are at the call, the tool guard's verdict as Claude Code's deny, else {}.
func TestPreToolUseAnswersFromTheGuard(t *testing.T) {
	a := tid(t, "alpha")
	w := newHookWorld(t, a)
	for _, c := range []struct {
		name      string
		role      string
		liaison   bool
		tool, cmd string
		deny      bool
		reasonHas string
	}{
		{"a coordinator asking, with a liaison", proto.RoleCoordinator, true, "AskUserQuestion", "", true, "teamchat ask-human"},
		{"a coordinator asking, with none", proto.RoleCoordinator, false, "AskUserQuestion", "", false, ""},
		{"a worker asking", proto.RoleWorker, true, "AskUserQuestion", "", false, ""},
		{"a liaison reading", proto.RoleLiaison, true, "Read", "", false, ""},
		{"a liaison editing", proto.RoleLiaison, true, "Edit", "", true, toolguard.RuleWriteTool},
		{"a liaison's unknown tool", proto.RoleLiaison, true, "Mystery", "", true, toolguard.RuleUnclassifiedTool},
		{"a liaison's push", proto.RoleLiaison, true, "Bash", "git push", true, toolguard.RuleCommand},
		{"a liaison's recv", proto.RoleLiaison, true, "Bash", "teamchat recv", false, ""},
		{"a liaison's Bash with no command", proto.RoleLiaison, true, "Bash", "", true, "toolguard"},
	} {
		seatAs(w, a, c.role, c.liaison)
		got := w.preToolUse(c.tool, c.cmd)
		if !c.deny {
			if got != "{}" {
				t.Errorf("%s: answered %s", c.name, got)
			}
			continue
		}
		if !strings.HasPrefix(got, denyPrefix) || !strings.Contains(got, c.reasonHas) {
			t.Errorf("%s: answered %s, want a denial naming %q", c.name, got, c.reasonHas)
		}
	}
}

// The liaison fact is read at each call: the same coordinator is refused while the liaison is on
// the roster and allowed again once it is not.
func TestPreToolUseLiaisonPerCall(t *testing.T) {
	a := tid(t, "alpha")
	w := newHookWorld(t, a)
	seatAs(w, a, proto.RoleCoordinator, true)
	if got := w.preToolUse("AskUserQuestion", ""); !strings.HasPrefix(got, denyPrefix) {
		t.Fatalf("with a liaison: %s", got)
	}
	seatAs(w, a, proto.RoleCoordinator, false)
	if got := w.preToolUse("AskUserQuestion", ""); got != "{}" {
		t.Fatalf("with no liaison: %s", got)
	}
}

// A seat whose role is not known yet holds no role to judge by: its calls are not refused, and
// the op records nothing in session.json.
func TestPreToolUseWithNoRoleAllows(t *testing.T) {
	a := tid(t, "alpha")
	w := newHookWorld(t, a)
	if got := w.preToolUse("AskUserQuestion", ""); got != "{}" {
		t.Fatalf("answered %s", got)
	}
}

// Any one team's refusal refuses the call: a seat that is a coordinator under one team and a
// liaison under another is held to both.
func TestPreToolUseAnyTeamRefuses(t *testing.T) {
	a, b := tid(t, "alpha"), tid(t, "bravo")
	w := newHookWorld(t, a, b)
	seatAs(w, a, proto.RoleWorker, false)
	seatAs(w, b, proto.RoleLiaison, true)
	if got := w.preToolUse("Edit", ""); !strings.HasPrefix(got, denyPrefix) {
		t.Fatalf("answered %s", got)
	}
}

// A call whose payload named no tool is refused for a liaison, which cannot be judged, and
// passed for a seat that is no liaison.
func TestPreToolUseNoTool(t *testing.T) {
	a := tid(t, "alpha")
	w := newHookWorld(t, a)
	unreadable := wire.HookArgs{Payload: wire.PayloadUnusable, Unusable: new(wire.UnusableJSON), UnusableBytes: new(int64(3))}
	seatAs(w, a, proto.RoleWorker, false)
	if got := w.hookWith(wire.OpHookPreToolUse, unreadable); got != "{}" {
		t.Fatalf("a worker: %s", got)
	}
	seatAs(w, a, proto.RoleLiaison, true)
	if got := w.hookWith(wire.OpHookPreToolUse, unreadable); !strings.HasPrefix(got, denyPrefix) {
		t.Fatalf("a liaison: %s", got)
	}
}
