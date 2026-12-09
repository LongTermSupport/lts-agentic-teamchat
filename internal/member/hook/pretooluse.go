package hook

import (
	"encoding/json"
	"unicode/utf8"

	"github.com/LongTermSupport/lts-agentic-go-kit/stdinread"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/hooktext"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/subagent"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/wire"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/cli"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// opPreToolUse is the pre-tool-use hook's op: not a link op, since the hook judges the call alone
// and never dials the link (Plan 00005 D2).
const opPreToolUse = "pre-tool-use"

// The PreToolUse payload keys the guard reads.
const (
	keyAgentID   = "agent_id"
	keyToolName  = "tool_name"
	keyToolInput = "tool_input"
	keyCommand   = "command"
)

// maxCommand bounds the command text the guard judges. It equals the payload limit, so a command
// past it is a payload past the limit, which is read as nothing and allowed: a known limit, kept
// in docs/subagents.md.
const maxCommand = wire.MaxHookStdin

// preToolUse is the answer to one PreToolUse event: Claude Code's deny answer for a sub-agent's
// call that subagent.Decide refuses, else {}. A payload that cannot be read is {}: it names no
// sub-agent, and refusing it would block the main session's every call.
func preToolUse(e cli.Env, clk stdinread.Clock) hooktext.Answer {
	if e.Stdin == nil {
		return hooktext.Empty()
	}
	data, err := stdinread.Read(e.Stdin, stdinread.Options{Prog: "teamchat hook", Err: e.Stderr, Limit: maxStdin + 1, Clock: clk})
	if err != nil || len(data) > maxStdin || !utf8.Valid(data) {
		return hooktext.Empty()
	}
	v, err := proto.ForeignObject(data, keyAgentID, keyToolName, keyToolInput)
	if err != nil {
		return hooktext.Empty()
	}
	call := subagent.Call{AgentID: text(field(v, keyAgentID, wire.MaxHookSessionID)), Tool: text(field(v, keyToolName, wire.MaxHookWord))}
	if in, ok := v[keyToolInput]; ok && in.Kind() == proto.KindObject {
		if c, found := in.Get(keyCommand); found && c.Kind() == proto.KindString && len(c.Str()) <= maxCommand {
			call.Command = c.Str()
		}
	}
	call.Own = subagent.SelfOwn()
	verdict := subagent.Decide(call)
	if !verdict.Deny {
		return hooktext.Empty()
	}
	return deny(verdict.Reason)
}

// text is the string a field holds, "" when it is absent.
func text(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// deny is Claude Code's PreToolUse answer that refuses the call and gives the reason to the model.
func deny(reason string) hooktext.Answer {
	type out struct {
		Event    string `json:"hookEventName"`
		Decision string `json:"permissionDecision"`
		Reason   string `json:"permissionDecisionReason"`
	}
	line, err := json.Marshal(struct {
		Specific out `json:"hookSpecificOutput"`
	}{out{Event: "PreToolUse", Decision: "deny", Reason: reason}})
	if err != nil {
		// Strings always marshal; a failure still refuses the call, never allows it.
		return hooktext.Answer{Line: []byte(`{"hookSpecificOutput":{"hookEventName":"PreToolUse","permissionDecision":"deny","permissionDecisionReason":"refused"}}`)}
	}
	return hooktext.Answer{Line: line}
}
