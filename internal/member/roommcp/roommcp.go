// Package roommcp is `teamchat room-mcp`: the MCP server over stdin and stdout that gives the
// comms room seat its one tool, the mail notice (Plan 00024 Task 1.6). The seat has no shell, so
// this is how it runs `mail-notice`; the verb's own parser judges the tool's arguments.
package roommcp

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/LongTermSupport/lts-agentic-go-kit/term"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/toolguard"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/cli"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// MaxLine bounds one message on stdin.
const MaxLine = 1 << 16

const (
	protocolVersion = "2025-06-18"
	verbMailNotice  = "mail-notice"
	argEvent        = "event_id"
	argKind         = "kind"

	codeParse    = -32700
	codeRequest  = -32600
	codeMethod   = -32601
	codeArgument = -32602
)

type response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type content struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type toolResult struct {
	Content []content `json:"content"`
	IsError bool      `json:"isError"`
}

// Main serves until stdin ends. A read it cannot make or an answer it cannot write ends it with
// a failure.
func Main(e cli.Env, _ cli.Invocation) term.ExitCode {
	if err := serve(e); err != nil {
		if _, werr := fmt.Fprintf(e.Stderr, "teamchat room-mcp: %v\n", err); werr != nil {
			return term.ExitCode(1)
		}
		return term.ExitCode(1)
	}
	return 0
}

func serve(e cli.Env) error {
	in := bufio.NewReaderSize(e.Stdin, MaxLine+1)
	out := json.NewEncoder(e.Stdout)
	for {
		line, long, err := readLine(in)
		if err != nil && !errors.Is(err, io.EOF) {
			return fmt.Errorf("read a message: %w", err)
		}
		r, answered := response{}, false
		switch {
		case long:
			r, answered = failed(nil, codeRequest, "the message is too long"), true
		case len(bytes.TrimSpace(line)) > 0:
			r, answered = handle(e, line)
		}
		if answered {
			if werr := out.Encode(r); werr != nil {
				return fmt.Errorf("write an answer: %w", werr)
			}
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
	}
}

// readLine is the next line; long says it was past MaxLine, and then all of it is consumed, so
// the line after it is a message's start.
func readLine(in *bufio.Reader) (line []byte, long bool, err error) {
	line, err = in.ReadSlice('\n')
	for errors.Is(err, bufio.ErrBufferFull) {
		long = true
		line, err = in.ReadSlice('\n')
	}
	return line, long, err
}

// handle is the answer to one message; a notification has none.
func handle(e cli.Env, line []byte) (response, bool) {
	// The id is echoed as it was sent, a string or a number.
	var msg struct {
		ID     json.RawMessage `json:"id"`
		Method *string         `json:"method"`
		Params json.RawMessage `json:"params"`
	}
	if err := json.Unmarshal(line, &msg); err != nil {
		return failed(nil, codeParse, "not a message: "+err.Error()), true
	}
	if msg.Method == nil {
		return failed(msg.ID, codeRequest, "the message names no method"), true
	}
	if msg.ID == nil {
		return response{}, false
	}
	switch *msg.Method {
	case "initialize":
		return result(msg.ID, map[string]any{
			"protocolVersion": protocolVersion,
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": toolguard.NoticeServer, "version": protocolVersion},
		}), true
	case "ping":
		return result(msg.ID, map[string]any{}), true
	case "tools/list":
		return result(msg.ID, map[string]any{"tools": []any{noticeTool()}}), true
	case "tools/call":
		return toolCall(e, msg.ID, msg.Params), true
	}
	return failed(msg.ID, codeMethod, "no such method: "+*msg.Method), true
}

func result(id json.RawMessage, v any) response {
	return response{JSONRPC: "2.0", ID: id, Result: v}
}

func failed(id json.RawMessage, code int, why string) response {
	return response{JSONRPC: "2.0", ID: id, Error: &rpcError{Code: code, Message: why}}
}

func noticeTool() map[string]any {
	return map[string]any{
		"name":        toolguard.NoticeName,
		"description": "Tell the coordinator that one mail in mail-in waits. No word of the mail goes with it.",
		"inputSchema": map[string]any{
			"type": "object",
			"properties": map[string]any{
				argEvent: map[string]any{"type": "string", "description": "the mail's own event id"},
				argKind:  map[string]any{"type": "string", "enum": proto.MailNoticeKinds},
			},
			"required":             []string{argEvent, argKind},
			"additionalProperties": false,
		},
	}
}

func toolCall(e cli.Env, id, params json.RawMessage) response {
	var p struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if err := json.Unmarshal(params, &p); err != nil || p.Name != toolguard.NoticeName {
		return failed(id, codeArgument, "the one tool is "+toolguard.NoticeName)
	}
	text, ok := post(e, p.Arguments)
	return result(id, toolResult{Content: []content{{Type: "text", Text: text}}, IsError: !ok})
}

// post runs mail-notice with the arguments, and is the verb's words and whether it posted.
func post(e cli.Env, arguments json.RawMessage) (string, bool) {
	var args map[string]string
	if err := json.Unmarshal(arguments, &args); err != nil {
		return "the arguments are not an object of two strings", false
	}
	event, kind := args[argEvent], args[argKind]
	if len(args) != 2 || event == "" || strings.HasPrefix(event, "-") || !slices.Contains(proto.MailNoticeKinds, kind) {
		return fmt.Sprintf("give %s (the mail's event id) and %s, one of %s", argEvent, argKind, strings.Join(proto.MailNoticeKinds, ", ")), false
	}
	var out strings.Builder
	call := e
	call.Args, call.Stdin, call.Stdout, call.Stderr = []string{verbMailNotice, event, kind}, io.LimitReader(nil, 0), &out, &out
	code := cli.Run(call)
	return out.String(), code == 0
}
