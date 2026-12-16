package apply

import (
	"context"
	"fmt"
	"slices"

	"github.com/LongTermSupport/lts-agentic-teamchat/declare"
)

// RunSwitch makes the coordinator switch the health tick decided (Plan 00002): sw names the seat to
// demote, the acting seat, and the seat to promote, which the declaration names the coordinator or a
// standby. The switch is recorded in the roster's pending record before any part of it is written,
// so a run that stops part way is finished by the next one with no new reading. A switch the roster
// no longer allows is refused with nothing written, and the tick decides again. A pending operation
// already recorded is finished instead, and no new switch is made in the same run.
func RunSwitch(ctx context.Context, d Deps, team declare.Team, sw Switch) (Result, error) {
	r := newRun(d, team, OpFailoverSwitch)
	err := r.switchTo(ctx, sw)
	r.res.Rooms = r.files.rooms
	return r.res, withOp(err, OpFailoverSwitch)
}

func (r *run) switchTo(ctx context.Context, sw Switch) error {
	if err := r.loadApplied(); err != nil {
		return err
	}
	f := &r.files.roster
	if f.Pending != nil {
		return r.rollForward(ctx)
	}
	if err := r.allowSwitch(sw); err != nil {
		return err
	}
	f.Pending = &Pending{Op: OpFailoverSwitch, Step: StepRecord, SinceMS: r.now(), Switch: &sw}
	if err := r.save(StepRecord); err != nil {
		return err
	}
	return r.finishSwitch(ctx, f.Pending)
}

// allowSwitch refuses a switch the roster and the declaration do not allow: the seat to demote must
// be the acting seat now, and the seat to promote another enrolled seat that reads human text and
// that the declaration names the coordinator or a standby.
func (r *run) allowSwitch(sw Switch) error {
	f := r.files.roster
	m, member := f.Members[sw.Promote]
	switch {
	case sw.Promote == "":
		return refused(StepRoles, fmt.Errorf("the coordinator switch names no seat to promote"))
	case sw.Demote != f.Coordinator:
		return refused(StepRoles, fmt.Errorf("the coordinator switch demotes %q, and the acting coordinator is %q", sw.Demote, f.Coordinator))
	case sw.Promote == f.Coordinator:
		return refused(StepRoles, fmt.Errorf("the coordinator switch promotes the acting coordinator %s", sw.Promote))
	case sw.Promote != r.team.Coordinator && !slices.Contains(r.team.Standbys, sw.Promote):
		return refused(StepRoles, fmt.Errorf("the coordinator switch promotes %s, which the declaration names neither coordinator nor standby", sw.Promote))
	case !member || m.State != MemberEnrolled || !m.HumanText:
		return refused(StepRoles, fmt.Errorf("the coordinator switch promotes %s, which is not an enrolled seat that reads human text", sw.Promote))
	}
	return nil
}
