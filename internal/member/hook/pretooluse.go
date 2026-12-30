package hook

import (
	"errors"
	"io/fs"
	"os"
	"unicode/utf8"

	"github.com/LongTermSupport/lts-agentic-go-kit/stdinread"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/hooktext"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/subagent"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/toolguard"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/wire"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/cli"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/client"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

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

// preToolUse is the answer to one PreToolUse event. A sub-agent's call that subagent.Decide
// refuses is Claude Code's deny answer, from the payload alone with no dial (Plan 00005 D2). Any
// other call is put to the link, which holds the seat's role and its team's roster and answers with
// the tool guard's verdict (Plan 00004 Task 4.1): its line is printed as it is. With no runtime the
// call is allowed ({}), as every hook's exit is 0 (OF1). With a link that gives no verdict, the
// call is denied for a seat the link has marked a liaison or a room seat and allowed for any other
// (toLink). A payload that cannot be read is sent to the link as unusable, which refuses it for a
// liaison or a room seat and passes it for any other seat.
func preToolUse(e cli.Env, d deps) hooktext.Answer {
	if locked(e) {
		return lockedAnswer(e, d)
	}
	if e.Stdin == nil {
		return hooktext.Empty()
	}
	data, err := stdinread.Read(e.Stdin, stdinread.Options{Prog: "teamchat hook", Err: e.Stderr, Limit: maxStdin + 1, Clock: d.clock})
	switch {
	case err != nil:
		return toLink(e, d, unreadable(wire.UnusableJSON, len(data)))
	case len(data) > maxStdin:
		return toLink(e, d, unreadable(wire.UnusableSize, len(data)))
	case !utf8.Valid(data):
		return toLink(e, d, unreadable(wire.UnusableUTF8, len(data)))
	}
	v, err := proto.ForeignObject(data, keyAgentID, keyToolName, keyToolInput)
	if err != nil {
		return toLink(e, d, unreadable(wire.UnusableJSON, len(data)))
	}
	call := subagent.Call{AgentID: text(field(v, keyAgentID, wire.MaxHookSessionID)), Tool: text(field(v, keyToolName, wire.MaxHookWord))}
	args := wire.HookArgs{Payload: wire.PayloadOK, Tool: field(v, keyToolName, wire.MaxHookWord)}
	if in, ok := v[keyToolInput]; ok && in.Kind() == proto.KindObject {
		if c, found := in.Get(keyCommand); found && c.Kind() == proto.KindString && len(c.Str()) <= maxCommand {
			call.Command = c.Str()
			if len(c.Str()) <= wire.MaxHookCommand {
				args.Command = new(c.Str())
			}
		}
	}
	call.Own = subagent.SelfOwn()
	if verdict := subagent.Decide(call); verdict.Deny {
		return deny(verdict.Reason)
	}
	return toLink(e, d, args)
}

// locked is whether the seat's launcher locked it as the room seat.
func locked(e cli.Env) bool { return e.Getenv(toolguard.LockEnv) != "" }

// lockedAnswer is a locked seat's verdict, from the payload alone: no link, mark or role is asked,
// and a payload that names no tool is denied.
func lockedAnswer(e cli.Env, d deps) hooktext.Answer {
	const unjudged = "teamchat's tool guard refuses this call: the seat is locked and the call names no readable tool"
	if e.Stdin == nil {
		return deny(unjudged)
	}
	data, err := stdinread.Read(e.Stdin, stdinread.Options{Prog: "teamchat hook", Err: e.Stderr, Limit: maxStdin + 1, Clock: d.clock})
	if err != nil || len(data) > maxStdin || !utf8.Valid(data) {
		return deny(unjudged)
	}
	v, err := proto.ForeignObject(data, keyToolName)
	if err != nil {
		return deny(unjudged)
	}
	tool := text(field(v, keyToolName, wire.MaxHookWord))
	verdict, err := toolguard.Decide(toolguard.Input{RoomSeat: true, Tool: tool})
	switch {
	case err != nil:
		return deny(unjudged)
	case !verdict.Allow:
		return deny("teamchat's tool guard refuses " + tool + " (" + verdict.Rule + "): " + verdict.Why)
	}
	return hooktext.Empty()
}

// unreadable is the args of a payload the hook could not use, of n bytes read.
func unreadable(why string, n int) wire.HookArgs {
	return wire.HookArgs{Payload: wire.PayloadUnusable, Unusable: &why, UnusableBytes: new(int64(n))}
}

// toLink puts the call to the link and prints its verdict. With no runtime the seat is unknown and
// the call is allowed ({}). With a runtime and no verdict from the link (it does not answer, or it
// refuses), a seat the link has marked a liaison is denied every call, and any other seat is
// allowed as before; a mark that cannot be read counts as a mark (issue 147).
func toLink(e cli.Env, d deps, args wire.HookArgs) hooktext.Answer {
	r, err := client.Runtime(e.Getenv)
	if err != nil {
		return hooktext.Empty()
	}
	got := d.askVerdict(e, r, event{op: wire.OpHookPreToolUse, name: "PreToolUse"}, args)
	if got.given {
		return got.answer
	}
	if _, err := os.Stat(r.LiaisonMark()); errors.Is(err, fs.ErrNotExist) {
		return got.answer
	}
	return deny(denyNoVerdict)
}

// denyNoVerdict is the reason a marked seat's call is denied when the link gives no verdict.
const denyNoVerdict = "teamchat's tool guard refuses this call: the seat is a liaison or a room seat and the link gave no verdict, so nothing is allowed until it does"

// text is the string a field holds, "" when it is absent.
func text(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// deny is Claude Code's PreToolUse answer that refuses the call and gives the reason to the model.
func deny(reason string) hooktext.Answer { return hooktext.Deny(reason) }
