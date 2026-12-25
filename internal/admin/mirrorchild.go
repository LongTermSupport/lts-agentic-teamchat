package admin

import (
	"context"
	"fmt"
	"strconv"

	"github.com/LongTermSupport/lts-agentic-teamchat/declare"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/apply"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/rooms"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// OpMirrorBeat is the child's rewrite of the roster mirror in the two mail rooms (Plan 00024): the
// heartbeat the health tick makes every time it runs, so the mail channel's reader and sender can
// tell the mirror is fresh. It changes nothing but the two state events.
const OpMirrorBeat = "mirror.beat"

// serveMirror rewrites the mirror from the team's roster file and rooms record, as the child reads
// them now. A restore, a carry or a drill import recorded for the team holds it off, as it holds
// off the failover verbs. A team with no channel writes nothing, which rooms.WriteMirror itself
// decides.
func serveMirror(ctx context.Context, open Opener, team declare.Team, args map[string]proto.Value) Answer {
	if a, held := guardHeld(OpMirrorBeat, team.ID, args); held {
		return a
	}
	o, err := open(ctx, team.ID, team.Port, "")
	if err != nil {
		return openFailure(err)
	}
	in, err := viewInput(team, o.Deps)
	if err != nil {
		return failure(ClassConfig, "the team's files: "+err.Error())
	}
	roster, err := apply.DeriveRoster(in.Roster, in.Team, in.Armed)
	if err != nil {
		return failure(ClassRefused, "the roster file does not make a valid roster: "+err.Error())
	}
	t := rooms.Team{Server: team.ServerName, Team: team.ID.String(), Description: team.Description, Colour: team.Colour, Roster: roster}
	if err = rooms.WriteMirror(ctx, o.Admin, t, in.Rooms, o.Deps.Now().UnixMilli()); err != nil {
		return failure(homeserverClass(err), "the roster mirror: "+err.Error())
	}
	return Answer{OK: true}
}

// ChildMirror is the health tick's health.Mirror: the beat made by the child over the applied
// team.json root reads. A team whose applied team declares no channel is skipped before the child
// is asked, so a host with no channel runs no process for it.
type ChildMirror struct {
	Child Child
	Root  string
	// OwnerUID owns the state root, for the child's drill-import guard.
	OwnerUID uint32
}

// Beat implements health.Mirror.
func (m ChildMirror) Beat(ctx context.Context, team paths.TeamID) error {
	t, tf, err := readTeamFile(m.Root, team)
	if err != nil {
		return err
	}
	if t.Comms == (proto.Comms{}) {
		return nil
	}
	args := proto.Obj(
		proto.M(keyTeamFile, tf), proto.M(keyRoot, proto.Str(m.Root)),
		proto.M(keyOwner, proto.Str(strconv.FormatUint(uint64(m.OwnerUID), 10))),
	)
	a, err := m.Child.Ask(ctx, Request{Op: OpMirrorBeat, Team: team, Args: args})
	if err == nil {
		err = answerFits(OpMirrorBeat, a)
	}
	if err != nil {
		return fmt.Errorf("the %s child: %w", paths.CtlUser, err)
	}
	if !a.OK {
		return &ChildError{Class: a.Error.Class, Message: a.Error.Message}
	}
	return nil
}
