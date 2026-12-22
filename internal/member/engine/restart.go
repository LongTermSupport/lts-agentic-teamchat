package engine

//startpath:out-file the engine's work once a team is held (delivery, sends, status, questions, reports, the state goroutine): not the add of a team, whose errors are returned to the verb that asked

import (
	"context"
	"errors"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/exits"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/wire"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

const (
	msgRestartRole   exits.Template = "restart refused ({}): only a team's coordinator, not parked, asks for a restart"
	msgRestartTarget exits.Template = "restart refused ({}): name one other seat of this team, not a coordinator and not parked; run status for the members"
	msgMetaRefused   exits.Template = "the homeserver forbids this member's restart request to the meta room of team {}; tell a human"
	msgRestartStdin  exits.Template = "restart reads no text; it takes the seat's handle"
	msgRestartNoMeta exits.Template = "team {} has no meta room, so a restart cannot be asked; tell a human"
)

// restart is Plan 00013's verb: the request for one seat of the team, named by its handle, to be
// started again, posted to the meta room as a typed event that carries nothing else. The seat is
// read as a send's addressee is, in the team's verified roster; proto.JudgeRestart judges it on
// send, and again on a queued send at its post.
func (e *Engine) restart(ctx context.Context, a wire.RestartArgs, stdin *string, out RecordWriter) wire.Done {
	if stdin != nil {
		return doneOf(exits.New(exits.CodeUsage, a.Team, msgRestartStdin))
	}
	st, to, err := e.addressed(ctx, a.Team, []string{a.Seat}, false)
	if err != nil {
		return doneOf(err)
	}
	return e.send(ctx, st, state.SendRestart, func(c proto.Composer) (proto.Outgoing, error) {
		o, err := c.Restart(proto.RestartRequest{Target: to[0]})
		if err != nil {
			return o, restartRefusal(st.id, err)
		}
		if c.Roster.Rooms.Meta == "" {
			return proto.Outgoing{}, exits.New(exits.CodeUsage, &st.id, msgRestartNoMeta, exits.Team(st.id))
		}
		return o, nil
	}, out)
}

// restartRefusal is a restart's refusal with the name of the check that failed; any other error
// is returned as it is.
func restartRefusal(t paths.TeamID, err error) error {
	re, ok := errors.AsType[*proto.RefusalError](err)
	if !ok || re.Detail == "" {
		return err
	}
	switch re.Reason {
	case proto.ReasonRole:
		return exits.New(exits.CodeRole, &t, msgRestartRole, exits.Name(re.Detail))
	case proto.ReasonTarget:
		return exits.New(exits.CodeTarget, &t, msgRestartTarget, exits.Name(re.Detail))
	}
	return err
}

// recheckRestart composes a queued restart again with roster r, so one the team no longer allows
// (this member no longer the coordinator, the seat parked or gone) is refused at its post.
func (e *Engine) recheckRestart(p nextPost, token string, r proto.Roster, v proto.Value) error {
	dc, reason := proto.DecodeContent(v, proto.MetaKeys)
	if reason != "" {
		return &proto.RefusalError{Reason: reason, Detail: "the queued content does not decode"}
	}
	c := proto.Composer{Server: p.server, Self: p.self, Token: token, Roster: r, Lookup: p.lookup.with(r), NowMs: e.cfg.Clock.WallMS()}
	_, err := c.Restart(dc.Restart)
	return err
}
