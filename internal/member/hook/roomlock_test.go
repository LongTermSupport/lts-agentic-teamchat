package hook

import (
	"io"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/toolguard"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/cli"
)

// lockedWorld is a seat its launcher locked, with no link listening.
func lockedWorld(t *testing.T) *world {
	t.Helper()
	w := newWorld(t)
	w.env[toolguard.LockEnv] = "1"
	return w
}

// Plan 00024 Task 1.6: the launcher's lock is judged in the hook alone, so it holds whatever the
// link, the team, the mark and the role are.
func TestALockedSeatIsRefusedEveryOtherToolWithNoLink(t *testing.T) {
	for name, stdin := range map[string]string{
		"a shell":      payloadOf("", "Bash", `{"command":"teamchat mail-notice x new"}`),
		"a read":       payloadOf("", "Read", `{"file_path":"/x"}`),
		"a sub-agent":  payloadOf("a1", "Read", `{"file_path":"/x"}`),
		"another MCP":  payloadOf("", "mcp__other__mail_notice", `{}`),
		"no tool":      `{"session_id":"s1"}`,
		"not json":     "not json",
		"not utf8":     "\xff",
		"too big":      strings.Repeat("a", maxStdin+1),
		"repeated key": `{"tool_name":"ToolSearch","tool_name":"Bash"}`,
	} {
		w := lockedWorld(t)
		w.stdin = stdin
		if got := w.hook("pre-tool-use"); !strings.HasPrefix(got, denyHead) {
			t.Errorf("%s: answered %s", name, got)
		}
		if w.dials.Load() != 0 {
			t.Errorf("%s: %d dials", name, w.dials.Load())
		}
	}
}

func TestALockedSeatMayUseTheNoticeTool(t *testing.T) {
	for _, tool := range []string{toolguard.NoticeTool, "ToolSearch"} {
		w := lockedWorld(t)
		w.stdin = payloadOf("", tool, `{}`)
		if got := w.hook("pre-tool-use"); got != "{}" {
			t.Errorf("%s: answered %s", tool, got)
		}
	}
}

// With no runtime there is no link, and the lock holds all the same.
func TestALockedSeatWithNoRuntimeIsStillLocked(t *testing.T) {
	w := lockedWorld(t)
	for k := range w.env {
		if k != toolguard.LockEnv {
			delete(w.env, k)
		}
	}
	w.stdin = payloadOf("", "Bash", `{"command":"ls"}`)
	if got := w.hook("pre-tool-use"); !strings.HasPrefix(got, denyHead) {
		t.Fatalf("answered %s", got)
	}
}

// Claude Code runs the call when a hook only fails, and blocks it on exit 2: a locked seat's
// answer that cannot be written must block.
func TestALockedSeatsUnwritableAnswerBlocksTheCall(t *testing.T) {
	r, out := io.Pipe()
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
	var errOut strings.Builder
	code := Main(cli.Env{
		Stdin: strings.NewReader(payloadOf("", "Bash", `{"command":"ls"}`)), Stdout: out, Stderr: &errOut,
		Getenv: func(k string) string {
			if k == toolguard.LockEnv {
				return "1"
			}
			return ""
		},
	}, cli.Invocation{Args: []string{"pre-tool-use"}})
	if code != 2 {
		t.Fatalf("exit %d", code)
	}
}
