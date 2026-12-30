package toolguard_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/toolguard"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

func in(role, tool, command string, liaisonActive bool) toolguard.Input {
	return toolguard.Input{Role: role, Tool: tool, Command: command, LiaisonActive: liaisonActive}
}

// Plan 00004 Tasks 4.1 to 4.3: the tool guard decides from the seat's role, whether a liaison is
// active, the tool and, for Bash, the command. It denies by name, and a call it cannot judge is an
// error, never a pass.
func TestDecide(t *testing.T) {
	const liaison, coordinator, worker = proto.RoleLiaison, proto.RoleCoordinator, proto.RoleWorker
	cases := []struct {
		name  string
		in    toolguard.Input
		allow bool
		rule  string
	}{
		{"a coordinator asking a human directly, with a liaison", in(coordinator, "AskUserQuestion", "", true), false, toolguard.RuleAskUserQuestion},
		{"a coordinator asking a human directly, with none", in(coordinator, "AskUserQuestion", "", false), true, ""},
		{"a coordinator's other tool, with a liaison", in(coordinator, "Bash", "git push", true), true, ""},
		{"a worker asking a human", in(worker, "AskUserQuestion", "", true), true, ""},
		{"a worker editing", in(worker, "Edit", "", false), true, ""},
		{"a liaison reading", in(liaison, "Read", "", false), true, ""},
		{"a liaison searching", in(liaison, "Grep", "", false), true, ""},
		{"a liaison globbing", in(liaison, "Glob", "", false), true, ""},
		{"a liaison editing", in(liaison, "Edit", "", false), false, toolguard.RuleWriteTool},
		{"a liaison writing", in(liaison, "Write", "", false), false, toolguard.RuleWriteTool},
		{"a liaison in notebooks", in(liaison, "NotebookEdit", "", false), false, toolguard.RuleWriteTool},
		{"a liaison fetching", in(liaison, "WebFetch", "", false), false, toolguard.RuleUnclassifiedTool},
		{"a liaison's unknown tool", in(liaison, "Mystery", "", false), false, toolguard.RuleUnclassifiedTool},
		{"a liaison's recv", in(liaison, "Bash", "teamchat recv", false), true, ""},
		{"a liaison's status", in(liaison, "Bash", "teamchat status --team alpha", false), true, ""},
		{"a liaison's say", in(liaison, "Bash", "teamchat say --to-coordinator", false), false, toolguard.RuleCommand},
		{"a bare teamchat", in(liaison, "Bash", "teamchat", false), false, toolguard.RuleCommand},
		{"a liaison's git status", in(liaison, "Bash", "git status", false), true, ""},
		{"a liaison's git log", in(liaison, "Bash", "git log --oneline -5", false), true, ""},
		{"a liaison's commit", in(liaison, "Bash", "git commit -m x", false), false, toolguard.RuleCommand},
		{"a liaison's push", in(liaison, "Bash", "git push", false), false, toolguard.RuleCommand},
		{"a git option that writes", in(liaison, "Bash", "git diff --output=/tmp/x", false), false, toolguard.RuleCommand},
		{"a git diff of any file outside the repository", in(liaison, "Bash", "git diff --no-index /dev/null /etc/hosts", false), false, toolguard.RuleCommand},
		{"a git option before its verb", in(liaison, "Bash", "git -c core.pager=x log", false), false, toolguard.RuleCommand},
		{"a liaison's ls", in(liaison, "Bash", "ls -la docs", false), true, ""},
		{"a second command", in(liaison, "Bash", "ls; rm -rf x", false), false, toolguard.RuleCommand},
		{"a pipe", in(liaison, "Bash", "teamchat recv | tee f", false), false, toolguard.RuleCommand},
		{"a redirect", in(liaison, "Bash", "ls > f", false), false, toolguard.RuleCommand},
		{"a substitution", in(liaison, "Bash", "ls $(x)", false), false, toolguard.RuleCommand},
		{"a command that is not known", in(liaison, "Bash", "curl https://host.example", false), false, toolguard.RuleCommand},
	}
	for _, c := range cases {
		v, err := toolguard.Decide(c.in)
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if v.Allow != c.allow || v.Rule != c.rule {
			t.Errorf("%s: allow %v rule %q, want %v %q", c.name, v.Allow, v.Rule, c.allow, c.rule)
		}
		if !v.Allow && v.Why == "" {
			t.Errorf("%s: a denial that names nothing", c.name)
		}
	}
}

// A call the guard cannot judge is a failure, not a pass.
func TestDecideRefusesWhatItCannotJudge(t *testing.T) {
	cases := []struct {
		name string
		in   toolguard.Input
	}{
		{"no role", in("", "Read", "", false)},
		{"no tool", in(proto.RoleLiaison, "", "", false)},
		{"a Bash with no command", in(proto.RoleLiaison, "Bash", "", false)},
		{"a blank command", in(proto.RoleLiaison, "Bash", "   ", false)},
	}
	for _, c := range cases {
		v, err := toolguard.Decide(c.in)
		if err == nil {
			t.Errorf("%s: decided %+v, want an error", c.name, v)
			continue
		}
		if !strings.Contains(err.Error(), "toolguard") {
			t.Errorf("%s: the error does not name the guard: %v", c.name, err)
		}
	}
}

// Plan 00024 Task 1.6: the room seat reads mail from outside the team, so the one thing it may do
// is post the mail notice. Every other tool is refused, whatever its role and before it has one.
func TestTheRoomSeatMayUseOnlyTheNoticeTool(t *testing.T) {
	for _, role := range []string{"", "worker", "coordinator", "liaison"} {
		for _, tool := range []string{toolguard.NoticeTool, "ToolSearch"} {
			v, err := toolguard.Decide(toolguard.Input{Role: role, RoomSeat: true, Tool: tool})
			if err != nil || !v.Allow {
				t.Errorf("role %q, %s: %+v %v", role, tool, v, err)
			}
		}
		for _, tool := range []string{"Bash", "Read", "Grep", "Glob", "Edit", "Write", "WebFetch", "WebSearch", "Agent", "Skill", "SendMessage", "AskUserQuestion", "mcp__other__mail_notice", "Mystery"} {
			v, err := toolguard.Decide(toolguard.Input{Role: role, RoomSeat: true, Tool: tool, Command: "teamchat mail-notice x new"})
			if err != nil || v.Allow || v.Rule != toolguard.RuleRoomSeatTool {
				t.Errorf("role %q, %s: %+v %v", role, tool, v, err)
			}
		}
	}
}

func TestTheRoomSeatsUnnamedCallCannotBeJudged(t *testing.T) {
	if _, err := toolguard.Decide(toolguard.Input{RoomSeat: true}); !errors.Is(err, toolguard.ErrUnjudgeable) {
		t.Fatalf("error %v", err)
	}
}
