package hook

import (
	"strings"
	"testing"
)

// payloadOf is a PreToolUse payload: the session, the tool and its input, and the sub-agent's id
// when the call is a sub-agent's.
func payloadOf(agent, tool, input string) string {
	id := ""
	if agent != "" {
		id = `"agent_id":"` + agent + `",`
	}
	return `{"session_id":"s1",` + id + `"hook_event_name":"PreToolUse","tool_name":"` + tool + `","tool_input":` + input + `}`
}

const denyHead = `{"hookSpecificOutput":{"hookEventName":"PreToolUse","permissionDecision":"deny","permissionDecisionReason":`

// A sub-agent's call to a teamchat verb that speaks is denied with Claude Code's deny answer, and
// the hook never dials the link: it judges the call alone (Plan 00005 D2).
func TestPreToolUseDeniesASubagentsSend(t *testing.T) {
	w := newWorld(t)
	w.stdin = payloadOf("a1", "Bash", `{"command":"teamchat send hello"}`)
	got := w.hook("pre-tool-use")
	if !strings.HasPrefix(got, denyHead) {
		t.Fatalf("answer %s", got)
	}
	if w.dials.Load() != 0 {
		t.Fatalf("%d dials", w.dials.Load())
	}
}

// The main session's own call is allowed whatever it says: with no agent id the text is not read.
func TestPreToolUseAllowsTheMainSession(t *testing.T) {
	w := newWorld(t)
	w.stdin = payloadOf("", "Bash", `{"command":"teamchat send hello"}`)
	if got := w.hook("pre-tool-use"); got != "{}" {
		t.Fatalf("answer %s", got)
	}
	if w.dials.Load() != 0 {
		t.Fatalf("%d dials", w.dials.Load())
	}
}

// A sub-agent starting a further sub-agent is denied, and a sub-agent's read-only call is allowed.
func TestPreToolUseJudgesASubagentsTools(t *testing.T) {
	cases := []struct {
		tool, input string
		deny        bool
	}{
		{"Agent", `{"prompt":"go"}`, true},
		{"Task", `{"prompt":"go"}`, true},
		{"Bash", `{"command":"ls -l"}`, false},
		{"Read", `{"file_path":"/x"}`, false},
	}
	for _, c := range cases {
		w := newWorld(t)
		w.stdin = payloadOf("a1", c.tool, c.input)
		got := w.hook("pre-tool-use")
		if denied := strings.HasPrefix(got, denyHead); denied != c.deny || (!c.deny && got != "{}") {
			t.Errorf("%s %s: answer %s, want deny %v", c.tool, c.input, got, c.deny)
		}
	}
}

// A payload the hook cannot read is allowed, not guessed at: it names no sub-agent, and the main
// session's every call would be blocked otherwise.
func TestPreToolUseWithAnUnreadablePayloadAllows(t *testing.T) {
	for _, in := range []string{"", "\xff not json", `[1]`, `{"agent_id":"a1","agent_id":"a2"}`} {
		w := newWorld(t)
		w.stdin = in
		if got := w.hook("pre-tool-use"); got != "{}" {
			t.Errorf("stdin %q: answer %s", in, got)
		}
	}
}
