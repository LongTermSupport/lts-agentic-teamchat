package engine

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/exits"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/wire"
)

const msgMailAccount exits.Template = "this seat is a mail account: it serves verify and status only, not {}"

// commsAllowed are the only ops a mail account's engine serves (Plan 00024 Task 1.12). It is an
// allow-list: an op added to the link later is refused here until someone allows it on purpose.
var commsAllowed = []string{wire.OpVerify, wire.OpStatus}

// ErrMailAccountAlone is an add the engine refuses because it would put a mail account's team beside
// another team: a mail account's engine holds that one team only, so the account lives in a process
// of its own and an ordinary seat's engine is as it was.
var ErrMailAccountAlone = errors.New("engine: a mail account's engine holds that one team only")

// isMail is whether h's seat is a mail account: its bundle said so at the add, or its team has
// learned it since (a bundle that was torn at the add and read later).
func (h *held) isMail() bool {
	return h.aloneErr == "" && (h.commsKind != "" || (h.team != nil && h.team.CommsKind() != ""))
}

// enforceMailAlone judges the one-team rule again, on the state goroutine, for a team that learned
// it is a mail account after its add (a bundle that was torn then and read since). The learner is
// taken down alone, its goroutine cancelled and the reason shown as its health, so the team beside
// it is served as an ordinary team and not refused for a neighbour's file.
func (e *Engine) enforceMailAlone() {
	live := 0
	for _, h := range e.teams {
		if !h.removed && h.aloneErr == "" {
			live++
		}
	}
	if live < 2 {
		return
	}
	for id, h := range e.teams {
		if h.removed || !h.isMail() {
			continue
		}
		h.aloneErr = fmt.Sprintf("%v: team %s learned it is a mail account beside another team", ErrMailAccountAlone, id)
		e.logf("team %s: %s", id, h.aloneErr)
		if h.cancel != nil {
			h.cancel()
		}
		e.publish()
	}
}

// checkMailAlone is the refusal of adding h, on the state goroutine: any other team held and either
// side a mail account. Nothing is held for a refused add; the link shows it as a team that is down,
// with this reason.
func (e *Engine) checkMailAlone(h *held) error {
	for id, o := range e.teams {
		if o.removed || id == h.id {
			continue
		}
		if h.isMail() || o.isMail() {
			return fmt.Errorf("%w: team %s is not added beside team %s", ErrMailAccountAlone, h.id, id)
		}
	}
	return nil
}

// mailRefusal is the refusal of op when this engine holds a mail account's team, and nothing when it
// does not or op is on the allow-list. It judges the op before its args are read, so no shape of
// args opens a refused op. The engine holds a mail team alone (checkMailAlone), so the refusal is
// for the one team it serves.
func (e *Engine) mailRefusal(ctx context.Context, op string) (wire.Done, bool) {
	mail := false
	if err := e.do(ctx, func() {
		e.enforceMailAlone()
		for _, h := range e.teams {
			if !h.removed && h.isMail() {
				mail = true
			}
		}
	}); err != nil {
		return doneOf(err), true
	}
	if !mail || slices.Contains(commsAllowed, op) {
		return wire.Done{}, false
	}
	return doneOf(exits.New(exits.CodeUsage, nil, msgMailAccount, exits.Name(op))), true
}
