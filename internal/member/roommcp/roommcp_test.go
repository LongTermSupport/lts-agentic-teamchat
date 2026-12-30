package roommcp_test

import (
	"io"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/term"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/roommcp"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/toolguard"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/cli"
)

// notice is a mail-notice verb that records what it was asked and answers as told.
type notice struct {
	calls  [][]string
	out    string
	errOut string
	code   term.ExitCode
}

func (n *notice) run(e cli.Env, inv cli.Invocation) term.ExitCode {
	n.calls = append(n.calls, inv.Args)
	if _, err := io.WriteString(e.Stdout, n.out); err != nil {
		return 1
	}
	if _, err := io.WriteString(e.Stderr, n.errOut); err != nil {
		return 1
	}
	return n.code
}

// serve gives the server the lines on stdin and returns its answers, one per line.
func serve(t *testing.T, n *notice, lines ...string) []string {
	t.Helper()
	var out, errOut strings.Builder
	code := roommcp.Main(cli.Env{
		Stdin: strings.NewReader(strings.Join(lines, "\n") + "\n"), Stdout: &out, Stderr: &errOut,
		Getenv: func(string) string { return "" }, Verbs: map[string]cli.RunFunc{"mail-notice": n.run},
	}, cli.Invocation{})
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	if out.Len() == 0 {
		return nil
	}
	return strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n")
}

const eventID = "$aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

// call is a tools/call message with the id 1.
func call(name, args string) string {
	return `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"` + name + `","arguments":` + args + `}}`
}

// Plan 00024 Task 1.6: the room seat's MCP server offers one tool, the mail notice.
func TestTheServerOffersOnlyTheMailNotice(t *testing.T) {
	got := serve(t, &notice{},
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"c","version":"1"}}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":"two","method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"ping"}`,
	)
	if len(got) != 3 {
		t.Fatalf("answers %q", got)
	}
	for i, wants := range [][]string{
		{`"id":1`, `"protocolVersion":"2025-06-18"`, `"tools":{}`, `"name":"` + toolguard.NoticeServer + `"`},
		{`"id":"two"`, `"name":"` + toolguard.NoticeName + `"`, `"event_id"`, `"kind"`, `"enum":["new","approval-needed","refused"]`},
		{`"id":3`, `"result":{}`},
	} {
		for _, w := range wants {
			if !strings.Contains(got[i], w) {
				t.Errorf("answer %d is %s, without %s", i, got[i], w)
			}
		}
	}
	if n := strings.Count(got[1], `"inputSchema"`); n != 1 {
		t.Errorf("%d tools", n)
	}
}

func TestACallPostsTheNoticeThroughTheVerb(t *testing.T) {
	n := &notice{out: "posted\n"}
	got := serve(t, n, call(toolguard.NoticeName, `{"event_id":"`+eventID+`","kind":"new"}`))
	if len(got) != 1 || !strings.Contains(got[0], `"isError":false`) || !strings.Contains(got[0], `posted`) {
		t.Fatalf("answers %q", got)
	}
	if len(n.calls) != 1 || strings.Join(n.calls[0], " ") != eventID+" new" {
		t.Fatalf("calls %q", n.calls)
	}
}

func TestARefusedNoticeIsTheToolsError(t *testing.T) {
	n := &notice{errOut: "no such mail\n", code: 3}
	got := serve(t, n, call(toolguard.NoticeName, `{"event_id":"`+eventID+`","kind":"new"}`))
	if len(got) != 1 || !strings.Contains(got[0], `"isError":true`) || !strings.Contains(got[0], "no such mail") {
		t.Fatalf("answers %q", got)
	}
}

// The verb's own parser judges the arguments, so words that are no event id or kind post nothing.
func TestBadArgumentsPostNothing(t *testing.T) {
	for _, args := range []string{
		`{"event_id":"--team","kind":"new"}`,
		`{"event_id":"` + eventID + `","kind":"hello"}`,
		`{"event_id":"` + eventID + `"}`,
		`{"event_id":7,"kind":"new"}`,
		`{"event_id":"` + eventID + `","kind":"new","team":"x"}`,
		`[]`,
	} {
		n := &notice{}
		got := serve(t, n, call(toolguard.NoticeName, args))
		if len(got) != 1 || !strings.Contains(got[0], `"isError":true`) || len(n.calls) != 0 {
			t.Errorf("%s: answers %q, calls %q", args, got, n.calls)
		}
	}
}

func TestWhatTheServerDoesNotKnowIsAnError(t *testing.T) {
	for line, code := range map[string]string{
		call("other", `{}`): "-32602",
		`{"jsonrpc":"2.0","id":1,"method":"resources/list"}`: "-32601",
		`not json`:                 "-32700",
		`{"jsonrpc":"2.0","id":1}`: "-32600",
	} {
		n := &notice{}
		got := serve(t, n, line)
		if len(got) != 1 || !strings.Contains(got[0], `"code":`+code) || len(n.calls) != 0 {
			t.Errorf("%s: answers %q", line, got)
		}
	}
}

// A line past the bound ends the server with a failure: what follows it cannot be trusted to be a
// message's start.
func TestALinePastTheBoundIsRefusedAndTheNextIsServed(t *testing.T) {
	for _, size := range []int{roommcp.MaxLine + 1, 3 * roommcp.MaxLine} {
		got := serve(t, &notice{}, strings.Repeat("a", size), `{"jsonrpc":"2.0","id":7,"method":"ping"}`)
		if len(got) != 2 || !strings.Contains(got[0], `"code":-32600`) || !strings.Contains(got[1], `"id":7`) {
			t.Errorf("a line of %d bytes: answers %q", size, got)
		}
	}
}

func TestAFailedWriteEndsTheServer(t *testing.T) {
	var errOut strings.Builder
	r, w := io.Pipe()
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
	code := roommcp.Main(cli.Env{
		Stdin: strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"ping"}` + "\n"), Stdout: w, Stderr: &errOut,
	}, cli.Invocation{})
	if code == 0 || errOut.Len() == 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut.String())
	}
}
