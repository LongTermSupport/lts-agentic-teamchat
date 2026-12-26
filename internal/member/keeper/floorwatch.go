package keeper

import (
	"errors"
	"io/fs"
	"time"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/modelladder"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// floorPoll is how often the keeper reads what the status line recorded and judges it against the
// floor of the launch.
const floorPoll = 5 * time.Second

// judgeFloor is Plan 00003 Task 3.2: the keeper reads the run's observed.json, judges it against
// the floor of the launch, writes the verdict beside the run state when it changed, or when an
// unchanged one was last judged an announce period ago and this poll's evaluation succeeded (so the
// link can tell a keeper that is judging from one that stopped, and a keeper that cannot read its
// observation never refreshes a verdict it could not judge), and waits to do it again. A launch without a floor has nothing to judge; an observation that does not read is
// logged and judged as none, which is unverified and never a pass.
func (k *keeper) judgeFloor() {
	if k.floor == nil || k.finished || k.phase == ending {
		return
	}
	var model string
	var effort *string
	evaluated := true
	obs, err := state.Read(k.runRoot, k.run.Observed(), state.MaxObserved, state.DecodeObserved)
	switch {
	case err == nil:
		model, effort = obs.Model, obs.Effort
	case !errors.Is(err, fs.ErrNotExist):
		k.logf("the observation could not be read: %v", err)
		evaluated = false
	}
	next := state.Verdict{State: modelladder.Judge(*k.floor, model, effort).String(), Effort: effort}
	if model != "" {
		next.Model = &model
	}
	now := k.cfg.Clock.WallMS()
	if k.verdict == nil || !sameVerdict(*k.verdict, next) || evaluated && now-k.verdict.AtMS >= proto.KitAnnouncePeriod.Milliseconds() {
		next.AtMS = now
		if err := state.Write(k.runRoot, k.run.Verdict(), next); err != nil {
			k.logf("write %s: %v", k.run.Verdict(), err)
		} else {
			k.verdict = &next
			k.writeReports()
		}
	}
	k.after(floorPoll, k.judgeFloor)
}

// sameVerdict is whether two verdicts hold the same state, model and effort, whenever made.
func sameVerdict(a, b state.Verdict) bool {
	return a.State == b.State && sameText(a.Model, b.Model) && sameText(a.Effort, b.Effort)
}

// sameText is whether two optional texts are both none or equal.
func sameText(a, b *string) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}
