package apply

import (
	"context"
	"fmt"
	"slices"

	"github.com/LongTermSupport/lts-agentic-teamchat/declare"
)

// OpFailoverReturning names the run that sets or withdraws the returning marker.
const OpFailoverReturning = "failover.returning"

// RunReturning sets (on) or withdraws the failover's returning marker (Plan 00002): the primary is
// back, and the stand-in acting for it hands back after the wait. The marker is set only while a
// seat the declaration names a standby acts, so it can never name a primary that already leads;
// withdrawing an unset marker is no failure. A pending operation is finished instead, and the
// marker is left for the tick to decide again from a new reading. The roster is published with
// the marker, so the members read it from the roster they already follow.
func RunReturning(ctx context.Context, d Deps, team declare.Team, on bool) (Result, error) {
	r := newRun(d, team, OpFailoverReturning)
	err := r.returning(ctx, on)
	r.res.Rooms = r.files.rooms
	return r.res, withOp(err, OpFailoverReturning)
}

func (r *run) returning(ctx context.Context, on bool) error {
	if err := r.loadApplied(); err != nil {
		return err
	}
	f := r.files.roster
	if f.Pending != nil {
		return r.rollForward(ctx)
	}
	if on && !slices.Contains(r.team.Standbys, f.Coordinator) {
		return refused(StepRoles, fmt.Errorf("the returning marker is set only while a stand-in acts, and the acting coordinator is %q", f.Coordinator))
	}
	if f.Returning == on {
		return nil
	}
	r.setReturning(on)
	if err := r.save(StepRoles); err != nil {
		return err
	}
	r.note(fmt.Sprintf("returning %v", on))
	return r.converge(ctx, StepRooms)
}

// setReturning is the one place the roster file's returning marker is written.
func (r *run) setReturning(on bool) { r.files.roster.Returning = on }
