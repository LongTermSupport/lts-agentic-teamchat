package engine

import (
	"context"
	"slices"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/exits"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/wire"
)

const msgMailAccount exits.Template = "this seat is a mail account: it serves verify and status only, not {}"

// commsAllowed are the only ops a mail account's engine serves (Plan 00024 Task 1.12). It is an
// allow-list: an op added to the link later is refused here until someone allows it on purpose.
var commsAllowed = []string{wire.OpVerify, wire.OpStatus}

// mailRefusal is the refusal of op when this engine holds a mail account's team, and nothing when it
// does not or op is on the allow-list. It judges the op before its args are read, so no shape of
// args opens a refused op. An engine that holds a mail team among others serves the allow-list for
// all of them: a request names its team only after the handler resolves it, and the gate does not
// guess; a mail account's seat holds its one team.
func (e *Engine) mailRefusal(ctx context.Context, op string) (wire.Done, bool) {
	if slices.Contains(commsAllowed, op) {
		return wire.Done{}, false
	}
	mail := false
	if err := e.do(ctx, func() {
		for _, h := range e.teams {
			if !h.removed && h.team != nil && h.team.CommsKind() != "" {
				mail = true
			}
		}
	}); err != nil {
		return doneOf(err), true
	}
	if !mail {
		return wire.Done{}, false
	}
	return doneOf(exits.New(exits.CodeUsage, nil, msgMailAccount, exits.Name(op))), true
}
