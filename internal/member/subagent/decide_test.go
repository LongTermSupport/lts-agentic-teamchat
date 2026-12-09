package subagent

import (
	"strings"
	"testing"
)

func TestDecide(t *testing.T) {
	rows := []struct {
		name   string
		call   Call
		denied bool
		reason string
	}{
		{"main session speaks", Call{Tool: "Bash", Command: "teamchat say --to x"}, false, ""},
		{"main session starts an agent", Call{Tool: "Agent"}, false, ""},
		{"sub-agent speaks", Call{AgentID: "a1", Tool: "Bash", Command: "teamchat say --to x"}, true, "say"},
		{"sub-agent chain", Call{AgentID: "a1", Tool: "Bash", Command: "ls && teamchat ping --to x"}, true, "ping"},
		{"sub-agent reads", Call{AgentID: "a1", Tool: "Bash", Command: "teamchat inbox --team t"}, false, ""},
		{"sub-agent mentions", Call{AgentID: "a1", Tool: "Bash", Command: "grep 'teamchat say' f"}, false, ""},
		{"sub-agent runs admin", Call{AgentID: "a1", Tool: "Bash", Command: "teamchat-admin apply"}, true, "teamchat-admin"},
		{"sub-agent starts an agent", Call{AgentID: "a1", Tool: "Agent"}, true, "Agent"},
		{"sub-agent starts a task", Call{AgentID: "a1", Tool: "Task"}, true, "Task"},
		{"sub-agent unparsable", Call{AgentID: "a1", Tool: "Bash", Command: `teamchat say "x`}, true, "cannot be judged"},
		{"sub-agent dynamic", Call{AgentID: "a1", Tool: "Bash", Command: `$x say # teamchat`}, true, "cannot be judged"},
		{"sub-agent digest through a variable", Call{AgentID: "a1", Tool: "Bash", Command: `D=--digest; teamchat questions $D`}, true, "questions"},
		{"sub-agent redeliver through a variable", Call{AgentID: "a1", Tool: "Bash", Command: `teamchat dropped "$R"`}, true, "dropped"},
		{"sub-agent other tool", Call{AgentID: "a1", Tool: "Read"}, false, ""},
		{"sub-agent unrelated bash", Call{AgentID: "a1", Tool: "Bash", Command: `ls "x`}, false, ""},
	}
	for _, r := range rows {
		t.Run(r.name, func(t *testing.T) {
			got := Decide(r.call)
			if got.Deny != r.denied {
				t.Fatalf("Decide(%+v) = %+v, want deny %v", r.call, got, r.denied)
			}
			if r.denied && (!strings.Contains(got.Reason, r.reason) || !strings.Contains(got.Reason, "final reply")) {
				t.Errorf("reason %q lacks %q or the final reply", got.Reason, r.reason)
			}
		})
	}
}

// A call with no agent id is never parsed: the main session's text, however broken, is free.
func TestDecideDoesNotParseTheMainSession(t *testing.T) {
	if got := Decide(Call{Tool: "Bash", Command: `teamchat say "unterminated $(`}); got.Deny {
		t.Fatalf("denied the main session: %+v", got)
	}
}
