package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/exits"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/wire"
)

const (
	msgMailAccount exits.Template = "this seat is a mail account: it serves verify and status only, not {}"
	msgMailAlone   exits.Template = "team {} is a mail account that was taken down: a mail account's engine holds that one team only"
)

// commsAllowed are the only ops a mail account's engine serves (Plan 00024 Task 1.12). It is an
// allow-list: an op added to the link later is refused here until someone allows it on purpose.
var commsAllowed = []string{wire.OpVerify, wire.OpStatus}

// ErrMailAccountAlone is an add the engine refuses because it would put a mail account's team beside
// another team: a mail account's engine holds that one team only, so the account lives in a process
// of its own and an ordinary seat's engine is as it was.
var ErrMailAccountAlone = errors.New("engine: a mail account's engine holds that one team only")

// isMail is whether h's seat is a mail account: its bundle said so at the add, or its team has
// learned it since (a bundle that was torn at the add and read later). It stays true for the life of
// the team, taken down or not: that is a different question from whether the team still counts
// toward the one-team rule (countsAsMail), and the allow-list and every handler's refusal rest on
// this one.
func (h *held) isMail() bool {
	return h.commsKind != "" || (h.team != nil && h.team.CommsKind() != "")
}

// countsAsMail is whether h is a mail account the engine still serves: one the one-team rule has
// not taken down. The engine-wide allow-list gate applies while one is held; a taken-down one is
// refused by the handlers (takenDown) and no longer judges the team beside it.
func (h *held) countsAsMail() bool { return h.isMail() && h.aloneErr == "" }

// takenDown is whether the one-team rule took h down after its add. Every handler that resolves a
// team refuses it (eligible, heldFor, stoppedErr, provable), so no request that names it reaches a
// handler as an ordinary seat's.
func (h *held) takenDown() bool { return h.aloneErr != "" }

// enforceMailAlone judges the one-team rule again, on the state goroutine, for a team that learned
// it is a mail account after its add (a bundle that was torn then and read since). The learner is
// taken down alone, its goroutine cancelled and the reason shown as its health, so the team beside
// it is served as an ordinary team and not refused for a neighbour's file. With two live teams it
// takes down every mail team, a mail team that was first and alone included: two live teams of which
// one is a mail account is the state the rule forbids, and the engine does not guess which of them
// was meant. It runs on a Serve, so status reads stale until the next request.
func (e *Engine) enforceMailAlone() {
	live := 0
	for _, h := range e.teams {
		if !h.removed && !h.takenDown() {
			live++
		}
	}
	if live < 2 {
		return
	}
	for id, h := range e.teams {
		if h.removed || !h.countsAsMail() {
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
		if o.removed || id == h.id || o.takenDown() {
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
func (e *Engine) mailRefusal(ctx context.Context, req wire.Request) (wire.Done, bool) {
	op := req.Op
	// A request that names a team is judged on the name alone, leniently read: a shape the strict
	// decode refuses later is refused there, and a name that is no key reads as no name.
	var named struct {
		Team *paths.TeamID `json:"team"`
	}
	if json.Unmarshal(req.Args, &named) != nil {
		named.Team = nil
	}
	mail := false
	var downed error
	if err := e.do(ctx, func() {
		e.enforceMailAlone()
		for id, h := range e.teams {
			if h.removed {
				continue
			}
			if h.countsAsMail() {
				mail = true
			}
			if h.takenDown() && named.Team != nil && *named.Team == id && op != wire.OpStatus {
				downed = exits.New(exits.CodeUsage, named.Team, msgMailAlone, exits.Team(id))
			}
		}
	}); err != nil {
		return doneOf(err), true
	}
	if downed != nil {
		return doneOf(downed), true
	}
	if !mail || slices.Contains(commsAllowed, op) {
		return wire.Done{}, false
	}
	return doneOf(exits.New(exits.CodeUsage, nil, msgMailAccount, exits.Name(op))), true
}
