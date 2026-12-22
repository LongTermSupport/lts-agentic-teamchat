package engine

//startpath:out-file the engine's work once a team is held (delivery, sends, status, questions, reports, the state goroutine): not the add of a team, whose errors are returned to the verb that asked

import (
	"context"
	"fmt"
	"slices"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/exits"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/wire"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

const (
	msgBatchNone  exits.Template = "a batch holds at least one action"
	msgBatchOp    exits.Template = "{} is no send a batch carries; it carries reply, say, ping, thread, close and report"
	msgBatchWhole                = "teamchat batch refuses the whole batch, nothing was sent: line %d: %s"
	msgBatchStop                 = "teamchat batch stopped at line %d; sent before it: %d; none after it was run: %s"
)

// batch is Plan 00008 D4's op: every action of the batch is resolved and checked with its
// composer before the first is sent, so a refusal of any, whether of its form, of an addressee
// that is no member, of an item that is none, of its text or of a limit the batch's sends would
// reach together, refuses the batch whole, naming its line. The actions are then sent in order;
// a send that then fails stops the batch there, naming its line and how many were sent.
//
// A reply to a post in questions, thread and close cannot be composed ahead: each is composed
// against the questions index as the earlier sends leave it, so each runs, checks and sends at its
// turn (prepared.later); their arguments are checked before the first send.
func (e *Engine) batch(ctx context.Context, a wire.BatchArgs, out RecordWriter) wire.Done {
	if len(a.Actions) == 0 {
		return doneOf(exits.New(exits.CodeUsage, nil, msgBatchNone))
	}
	steps := make([]prepared, 0, len(a.Actions))
	for _, act := range a.Actions {
		p, err := e.prepAction(ctx, act)
		if err != nil {
			return refusedDone(act.Line, err)
		}
		steps = append(steps, p)
	}
	teams, line, err := e.composeAll(ctx, a.Actions, steps)
	if err != nil {
		return refusedDone(line, err)
	}
	for _, tp := range teams {
		if line, err := e.admitTeam(ctx, tp); err != nil {
			return refusedDone(line, err)
		}
	}
	for i, p := range steps {
		if d := e.sendPrepared(ctx, p, out); d.Error != nil {
			return stoppedDone(a.Actions[i].Line, i, d.Error)
		}
	}
	return wire.Done{}
}

// refusedDone is err's done with a message naming line, which refuses the whole batch.
func refusedDone(line int, err error) wire.Done {
	return namedDone(err, func(m string) string { return fmt.Sprintf(msgBatchWhole, line, m) })
}

// stoppedDone is err's done with a message naming line and the sent actions before it.
func stoppedDone(line, sent int, err error) wire.Done {
	return namedDone(err, func(m string) string { return fmt.Sprintf(msgBatchStop, line, sent, m) })
}

// namedDone is err's done, its exit and code kept, its message as say makes it.
func namedDone(err error, say func(string) string) wire.Done {
	d := doneOf(err)
	if d.Error == nil {
		return d
	}
	named := *d.Error
	named.Message = say(d.Error.Message)
	return wire.Done{Exit: d.Exit, Error: &named}
}

// actionArgs is an action's args decoded as its op's own Args type.
func actionArgs[T any](act wire.BatchAction) (T, error) {
	var a T
	err := wire.DecodeArgs(act.Args, &a)
	return a, err
}

// prepAction is act resolved as the op it names, up to its composer.
func (e *Engine) prepAction(ctx context.Context, act wire.BatchAction) (prepared, error) {
	switch act.Op {
	case wire.OpSay, wire.OpPing, wire.OpReply, wire.OpReport:
		return e.prepSend(ctx, act)
	case wire.OpThread, wire.OpClose:
		return e.prepQuestions(act)
	}
	return prepared{}, exits.New(exits.CodeUsage, nil, msgBatchOp, exits.Words(act.Op))
}

// prepSend is act, one of say, ping, reply and report, resolved up to its composer.
func (e *Engine) prepSend(ctx context.Context, act wire.BatchAction) (prepared, error) {
	switch act.Op {
	case wire.OpSay:
		a, err := actionArgs[wire.SayArgs](act)
		if err != nil {
			return prepared{}, err
		}
		if a.WaitContact {
			e.awaitContact(ctx, a.Team)
		}
		return e.prepSay(ctx, a, act.Stdin)
	case wire.OpPing:
		a, err := actionArgs[wire.PingArgs](act)
		if err != nil {
			return prepared{}, err
		}
		return e.prepPing(ctx, a, act.Stdin)
	case wire.OpReport:
		a, err := actionArgs[wire.ReportArgs](act)
		if err != nil {
			return prepared{}, err
		}
		return e.prepReport(ctx, a, act.Stdin, act.StdinBytes)
	}
	a, err := actionArgs[wire.ReplyArgs](act)
	if err != nil {
		return prepared{}, err
	}
	return e.prepReply(ctx, a, act.Stdin)
}

// prepQuestions is act, thread or close, with its args decoded and its run held for its turn.
func (e *Engine) prepQuestions(act wire.BatchAction) (prepared, error) {
	if act.Op == wire.OpThread {
		a, err := actionArgs[wire.ThreadArgs](act)
		if err != nil {
			return prepared{}, err
		}
		return prepared{later: func(ctx context.Context, out RecordWriter) wire.Done {
			return e.thread(ctx, a, act.Stdin, act.StdinBytes, out)
		}}, nil
	}
	a, err := actionArgs[wire.CloseArgs](act)
	if err != nil {
		return prepared{}, err
	}
	return prepared{later: func(ctx context.Context, out RecordWriter) wire.Done {
		return e.closeQuestions(ctx, a, act.Stdin, out)
	}}, nil
}

// teamParts are the composed sends of one team in a batch, with the line each came from.
type teamParts struct {
	st    sendTeam
	lines []int
	parts []composedSend
}

// serveBatch decodes a batch request and runs it.
func (e *Engine) serveBatch(ctx context.Context, req wire.Request, out RecordWriter) wire.Done {
	var a wire.BatchArgs
	if err := wire.DecodeArgs(req.Args, &a); err != nil {
		return doneOf(err)
	}
	return e.batch(ctx, a, out)
}

// composeAll composes every composable action of the batch, in order, and runs what a send checks
// before it charges: the forge for a reference, the reports room for a report. It gives each
// team's composed sends, which the batch then admits whole (admitTeam, over a copy of the team's
// store), so a limit the batch reaches at its second or later send is known before the first. On a
// refusal it gives the line that is refused and why.
func (e *Engine) composeAll(ctx context.Context, acts []wire.BatchAction, steps []prepared) ([]*teamParts, int, error) {
	var teams []*teamParts
	ending := func() wire.Done {
		return doneOf(exits.New(exits.CodeTimedOut, nil, msgBatchEnded))
	}
	for i, p := range steps {
		if p.later != nil {
			continue
		}
		cs, d, ok := e.composeSend(ctx, p.st, p.kind, p.compose, ending)
		if !ok {
			return nil, acts[i].Line, d.Error
		}
		if err := e.checkBeforeCharge(ctx, p, cs); err != nil {
			return nil, acts[i].Line, err
		}
		tp := teamPartsFor(&teams, p.st)
		tp.lines, tp.parts = append(tp.lines, acts[i].Line), append(tp.parts, cs)
	}
	return teams, 0, nil
}

const msgBatchEnded exits.Template = "the batch's check did not finish within the request's deadline; nothing was sent"

// teamPartsFor is the group of team st's sends in teams, added at the end when it has none.
func teamPartsFor(teams *[]*teamParts, st sendTeam) *teamParts {
	if i := slices.IndexFunc(*teams, func(t *teamParts) bool { return t.st.id == st.id }); i >= 0 {
		return (*teams)[i]
	}
	tp := &teamParts{st: st}
	*teams = append(*teams, tp)
	return tp
}

// checkBeforeCharge is the checks send makes between its compose and its charge: the forge's
// proof of a reference, and the reports room of a report. A reports room that cannot be reached is
// no refusal: that report is queued, as the verb queues it.
func (e *Engine) checkBeforeCharge(ctx context.Context, p prepared, cs composedSend) error {
	if cs.o.Forge != nil {
		if d, refused := e.forgeCheck(ctx, p.st, *cs.o.Forge); refused {
			return d.Error
		}
	}
	if p.kind == state.SendReport {
		if d, verdict := e.reportsRoomOK(ctx, p.st); verdict == reportsRefused {
			return d.Error
		}
	}
	return nil
}

// admitTeam is one team's sends admitted whole; the line of the first a limit refuses and why.
func (e *Engine) admitTeam(ctx context.Context, tp *teamParts) (int, error) {
	check, err := e.admitsAll(ctx, tp.st, tp.parts)
	if err != nil {
		return tp.lines[0], err
	}
	if check.part < 0 {
		return 0, nil
	}
	return tp.lines[check.part], e.admitRefused(tp.st.id, tp.parts[check.part], check)
}

// admitRefused is a whole check's refusal of one send as that send's own exit would be.
func (e *Engine) admitRefused(t paths.TeamID, part composedSend, check wholeCheck) error {
	window := proto.SeedWindow(part.c.Self, check.before.Outbox.Reports)
	return admitRefusal(t, check.refusal, part.c, &window, e.cfg.Clock.WallMS())
}
