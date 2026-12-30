package admin

import (
	"context"
	"fmt"
	"strconv"

	"github.com/LongTermSupport/lts-agentic-teamchat/declare"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/apply"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/carry"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/failover"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/restore"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/teamlock"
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
	if a, off := switchOff(apply.OpFailoverSwitch, args); off {
		return a
	}
	if a, held := guardHeld(apply.OpFailoverSwitch, team.ID, args); held {
		return a
	}
	o, err := open(ctx, team.ID, team.Port, "")
	if err != nil {
		return openFailure(err)
	}
	return answerOf(apply.RunSwitch(ctx, o.Deps, team, apply.Switch{Demote: demote.Str(), Promote: promote.Str()}))
}

// switchOff is the refusal of a failover verb whose request does not say the host's switch is on
// (Plan 00002 Task 4.6). The child's environment is PATH alone, so the switch reaches it in the
// request, from the tick's seam, which is built only while the switch is on.
func switchOff(op string, args map[string]proto.Value) (Answer, bool) {
	armed := args[keyArmed]
	if armed.Kind() != proto.KindBool {
		return failure(ClassFailed, "op "+op+" args: armed is true or false"), true
	}
	if !armed.Bool() {
		return failure(ClassRefused, "op "+op+" is refused: the host's coordinator failover switch is off"), true
	}
	return Answer{}, false
}

// guardHeld is the refusal of a failover verb while a restore, a carry or a drill import is recorded
// for the team (Plan 00002 Task 4.7): the guards the health tick asks before it calls the child, asked
// again by the child before it writes. The state root and its owner come in the request, as the
// child's environment is PATH alone.
func guardHeld(op string, team paths.TeamID, args map[string]proto.Value) (Answer, bool) {
	root, owner := args[keyRoot], args[keyOwner]
	if root.Kind() != proto.KindString || owner.Kind() != proto.KindString {
		return failure(ClassFailed, "op "+op+" args: root and owner are strings"), true
	}
	uid, err := strconv.ParseUint(owner.Str(), 10, 32)
	if err != nil {
		return failure(ClassFailed, "op "+op+" args: owner is a user id"), true
	}
	r := root.Str()
	if err := teamlock.All(restore.Guard(r), carry.Guard(r), carry.DrillImportGuard(r, uint32(uid)))(team); err != nil {
		return failure(ClassRefused, "op "+op+" is refused: "+err.Error()), true
	}
	return Answer{}, false
}

// serveReturning sets or withdraws the returning marker the health tick decided, in the child.
func serveReturning(ctx context.Context, open Opener, team declare.Team, args map[string]proto.Value) Answer {
	on := args[keyOn]
	if on.Kind() != proto.KindBool {
		return failure(ClassFailed, "op "+apply.OpFailoverReturning+" args: on is true or false")
	}
	if a, off := switchOff(apply.OpFailoverReturning, args); off {
		return a
	}
	if a, held := guardHeld(apply.OpFailoverReturning, team.ID, args); held {
		return a
	}
	o, err := open(ctx, team.ID, team.Port, "")
	if err != nil {
		return openFailure(err)
	}
	return answerOf(apply.RunReturning(ctx, o.Deps, team, on.Bool()))
}

// ChildFailover is the health tick's health.Failover: the decision made by the child over the
// applied team.json root reads under Root, a coordinator switch or the returning marker. A decision
// that is neither is an error, never passed over.
type ChildFailover struct {
	Child Child
	Root  string
	// OwnerUID owns the state root, for the child's drill-import guard.
	OwnerUID uint32
}

// Apply implements health.Failover.
func (f ChildFailover) Apply(ctx context.Context, team paths.TeamID, d failover.Decision) error {
	var op string
	var made []proto.Member
	switch d.Kind {
	case failover.KindSwitch, failover.KindFinish:
		op = apply.OpFailoverSwitch
		made = []proto.Member{proto.M(keyDemote, proto.Str(d.Switch.Demote)), proto.M(keyPromote, proto.Str(d.Switch.Promote))}
	case failover.KindSetReturning, failover.KindWithdrawReturning:
		op = apply.OpFailoverReturning
		made = []proto.Member{proto.M(keyOn, proto.Bool(d.Kind == failover.KindSetReturning))}
	case failover.KindNone:
		return fmt.Errorf("a %q decision is nothing to make", d.Kind)
	default:
		return fmt.Errorf("a %q decision is not one this build makes", d.Kind)
	}
	_, tf, err := readTeamFile(f.Root, team)
	if err != nil {
		return err
	}
	made = append(made, proto.M(keyArmed, proto.Bool(true)), proto.M(keyRoot, proto.Str(f.Root)), proto.M(keyOwner, proto.Str(strconv.FormatUint(uint64(f.OwnerUID), 10))))
	args := proto.Obj(append([]proto.Member{proto.M(keyTeamFile, tf)}, made...)...)
	a, err := f.Child.Ask(ctx, Request{Op: op, Team: team, Args: args})
	if err == nil {
		err = answerFits(op, a)
	}
	if err != nil {
		return fmt.Errorf("the %s child: %w", paths.CtlUser, err)
	}
	if !a.OK {
		return &ChildError{Class: a.Error.Class, Message: a.Error.Message}
	}
	return nil
}
