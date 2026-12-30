package hook

import (
	"os"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/wire"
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

// The main session's own call is not judged by its text here: with no agent id the hook leaves
// the verdict to the link, and a link that is not there allows it (Plan 00004 Task 4.1).
func TestPreToolUseAllowsTheMainSession(t *testing.T) {
	w := newWorld(t)
	w.stdin = payloadOf("", "Bash", `{"command":"teamchat send hello"}`)
	if got := w.hook("pre-tool-use"); got != "{}" {
		t.Fatalf("answer %s", got)
	}
}

// A call that is not a sub-agent's is put to the link as a pre-tool-use op carrying the tool and
// the command, and the link's answer is printed as it is, a denial included. The inbox socket and
// token are not sent: the verdict needs neither.
func TestPreToolUseAsksTheLink(t *testing.T) {
	w := newWorld(t)
	reason := denyHead + `"teamchat's tool guard refuses Edit (liaison-write-tool): Edit changes files"}}`
	l := w.listen(reason, done0)
	w.stdin = payloadOf("", "Edit", `{"file_path":"/x"}`)
	if got := w.hook("pre-tool-use"); got != reason {
		t.Fatalf("answer %s", got)
	}
	s := l.request(t)
	if s.req.Op != wire.OpHookPreToolUse || *s.args.Tool != "Edit" || s.args.Command != nil || s.args.Socket != nil || s.args.Token != nil {
		t.Fatalf("request %+v args %v", s.req, s.args)
	}
	w.stdin = payloadOf("", "Bash", `{"command":"teamchat recv"}`)
	w.hook("pre-tool-use")
	if s = l.request(t); *s.args.Tool != "Bash" || *s.args.Command != "teamchat recv" {
		t.Fatalf("args %v", s.args)
	}
}

// A sub-agent's call that is not refused locally goes to the link too, so a liaison's sub-agent is
// held to the liaison's set.
func TestPreToolUseSubagentAllowedGoesToLink(t *testing.T) {
	w := newWorld(t)
	l := w.listen(`{}`, done0)
	w.stdin = payloadOf("a1", "Read", `{"file_path":"/x"}`)
	if got := w.hook("pre-tool-use"); got != "{}" {
		t.Fatalf("answer %s", got)
	}
	if s := l.request(t); *s.args.Tool != "Read" {
		t.Fatalf("args %v", s.args)
	}
}

// A payload the hook cannot read is sent as unusable, so the link can refuse it for a liaison; a
// payload with no tool name is sent with none; a command past the wire's bound is sent as absent.
func TestPreToolUseSendsWhatItCouldNotRead(t *testing.T) {
	long := `{"command":"` + strings.Repeat("a", wire.MaxHookCommand+1) + `"}`
	for name, tc := range map[string]struct {
		stdin  string
		reason string
	}{
		"not json":                 {"not json", wire.UnusableJSON},
		"not utf8":                 {"\xff", wire.UnusableUTF8},
		"a repeated key":           {`{"agent_id":"a1","agent_id":"a2"}`, wire.UnusableJSON},
		"too big":                  {strings.Repeat("a", maxStdin+1), wire.UnusableSize},
		"no tool":                  {`{"session_id":"s1"}`, ""},
		"a command past the bound": {payloadOf("", "Bash", long), ""},
	} {
		w := newWorld(t)
		l := w.listen(`{}`, done0)
		w.stdin = tc.stdin
		if got := w.hook("pre-tool-use"); got != "{}" {
			t.Fatalf("%s: answer %s", name, got)
		}
		s := l.request(t)
		if tc.reason != "" {
			if s.args.Payload != wire.PayloadUnusable || *s.args.Unusable != tc.reason {
				t.Errorf("%s: args %v", name, s.args)
			}
			continue
		}
		if s.args.Payload != wire.PayloadOK || s.args.Command != nil {
			t.Errorf("%s: args %v", name, s.args)
		}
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

// Issue 147: a seat the link has marked a liaison is denied every tool when the link gives no
// verdict, whether it does not answer, refuses, or the seat has no link at all.
func TestMarkedLiaisonNoVerdict(t *testing.T) {
	for name, listen := range map[string]func(w *world){
		"no link listening": func(*world) {},
		"a link that refuses": func(w *world) {
			w.listen(`{"done":true,"exit":1,"error":{"message":"busy"}}`)
		},
	} {
		w := newWorld(t)
		if err := os.WriteFile(w.run.LiaisonMark(), []byte("liaison\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		listen(w)
		w.stdin = payloadOf("", "Bash", `{"command":"rm -rf x"}`)
		got := w.hook("pre-tool-use")
		if !strings.HasPrefix(got, denyHead) || !strings.Contains(got, "liaison") {
			t.Errorf("%s: answer %s", name, got)
		}
	}
}

// ...and a link that answers is believed: its verdict is printed as it is, a marked seat or not.
func TestPreToolUseBelievesTheLinkWhenItAnswers(t *testing.T) {
	w := newWorld(t)
	if err := os.WriteFile(w.run.LiaisonMark(), []byte("liaison\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	w.listen(`{}`, done0)
	w.stdin = payloadOf("", "Read", `{"file_path":"/x"}`)
	if got := w.hook("pre-tool-use"); got != "{}" {
		t.Fatalf("answer %s", got)
	}
}

// A seat with no mark is as before when the link is silent: its call is allowed.
func TestPreToolUseAllowsAnUnmarkedSeatWhenTheLinkIsSilent(t *testing.T) {
	w := newWorld(t)
	w.stdin = payloadOf("", "Bash", `{"command":"rm -rf x"}`)
	if got := w.hook("pre-tool-use"); got != "{}" {
		t.Fatalf("answer %s", got)
	}
}

// A mark that cannot be read is not a missing mark: the call is denied.
func TestPreToolUseDeniesWhenTheMarkCannotBeRead(t *testing.T) {
	w := newWorld(t)
	if err := os.Symlink(w.run.LiaisonMark(), w.run.LiaisonMark()); err != nil {
		t.Fatal(err)
	}
	w.stdin = payloadOf("", "Read", `{"file_path":"/x"}`)
	if got := w.hook("pre-tool-use"); !strings.HasPrefix(got, denyHead) {
		t.Fatalf("answer %s", got)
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
