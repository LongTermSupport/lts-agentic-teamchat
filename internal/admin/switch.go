package admin

import (
	"context"
	"fmt"

	"github.com/LongTermSupport/lts-agentic-teamchat/declare"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/apply"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/failover"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// serveSwitch runs the coordinator switch the health tick decided, in the child (Plan 00002): the
// two seats are strings, the demoted seat possibly empty when the acting seat is gone.
func serveSwitch(ctx context.Context, open Opener, team declare.Team, args map[string]proto.Value) Answer {
	demote, promote := args[keyDemote], args[keyPromote]
	if demote.Kind() != proto.KindString || promote.Kind() != proto.KindString {
		return failure(ClassFailed, "op "+apply.OpFailoverSwitch+" args: demote and promote are strings")
	}
	o, err := open(ctx, team.ID, team.Port, "")
	if err != nil {
		return openFailure(err)
	}
	return answerOf(apply.RunSwitch(ctx, o.Deps, team, apply.Switch{Demote: demote.Str(), Promote: promote.Str()}))
}

// ChildFailover is the health tick's health.Failover: the decision's switch made by the child over
// the applied team.json root reads under Root. A decision that is no switch is an error, never
// passed over.
type ChildFailover struct {
	Child Child
	Root  string
}

// Apply implements health.Failover.
func (f ChildFailover) Apply(ctx context.Context, team paths.TeamID, d failover.Decision) error {
	if d.Kind != failover.KindSwitch && d.Kind != failover.KindFinish {
		return fmt.Errorf("a %q decision is not a coordinator switch", d.Kind)
	}
	_, tf, err := readTeamFile(f.Root, team)
	if err != nil {
		return err
	}
	args := proto.Obj(
		proto.M(keyTeamFile, tf), proto.M(keyDemote, proto.Str(d.Switch.Demote)), proto.M(keyPromote, proto.Str(d.Switch.Promote)),
	)
	a, err := f.Child.Ask(ctx, Request{Op: apply.OpFailoverSwitch, Team: team, Args: args})
	if err == nil {
		err = answerFits(apply.OpFailoverSwitch, a)
	}
	if err != nil {
		return fmt.Errorf("the %s child: %w", paths.CtlUser, err)
	}
	if !a.OK {
		return &ChildError{Class: a.Error.Class, Message: a.Error.Message}
	}
	return nil
}
