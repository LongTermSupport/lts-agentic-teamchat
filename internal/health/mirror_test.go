package health

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/failover"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
	"github.com/LongTermSupport/lts-agentic-teamchat/status"
)

// Plan 00024: the health tick is the heartbeat of the roster mirror. The reader and the sender of
// the mail channel refuse the mirror once it is older than a bound, so the tick rewrites it every
// time it runs, under the team lock, after the failover step, so a switch made in a tick has its
// mirror written in the same tick.

// mirrorSeam keeps the teams it was asked to beat for, in order, and fails when told to.
type mirrorSeam struct {
	mu  sync.Mutex // the tick beats the teams of one run at once
	log *[]string
	err error
}

func (m *mirrorSeam) Beat(_ context.Context, team paths.TeamID) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	*m.log = append(*m.log, "mirror "+team.String())
	return m.err
}

// loggedSwitch is the failover seam that notes each switch it carries out.
type loggedSwitch struct {
	log   *[]string
	inner *switcher
}

func (s *loggedSwitch) Apply(ctx context.Context, team paths.TeamID, d failover.Decision) error {
	*s.log = append(*s.log, "switch")
	return s.inner.Apply(ctx, team, d)
}

func TestTheTickBeatsTheMirrorOncePerTeamEachTick(t *testing.T) {
	var log []string
	w := newWorld(t, "alpha", "beta")
	w.mirror = &mirrorSeam{log: &log}
	w.run(t)
	w.run(t)
	if got := strings.Join(log, ","); strings.Count(got, "mirror alpha") != 2 || strings.Count(got, "mirror beta") != 2 || len(log) != 4 {
		t.Fatalf("beats %v, want one per team per tick, four in all", log)
	}
}

func TestATickWithNoMirrorSeamBeatsNothing(t *testing.T) {
	w := newWorld(t, "alpha")
	if out := w.run(t); len(out) != 1 || out[0].Result != ResultWritten {
		t.Fatalf("outcomes %+v", out)
	}
	if rec := w.record(t, "alpha"); hasProblem(rec, "the roster mirror") {
		t.Fatalf("a team with no mirror seam has the problem %v", whats(rec.Problems))
	}
}

// A beat that fails is a status problem naming a fixed class and never the error's own text, the
// record is still written, and the next tick tries again: stale is refused by the readers, which is
// the safe side, so the problem is the way a person finds out.
func TestAFailedMirrorBeatIsAProblemAndTheRecordIsStillWritten(t *testing.T) {
	var log []string
	w := newWorld(t, "alpha")
	w.mirror = &mirrorSeam{log: &log, err: errors.New("matrix: 502 secret-looking-detail")}
	out := w.run(t)
	if len(out) != 1 || out[0].Result != ResultWritten {
		t.Fatalf("outcomes %+v: a failed beat must not fail the tick", out)
	}
	rec := w.record(t, "alpha")
	i := indexOfProblem(rec, "the roster mirror")
	if i < 0 {
		t.Fatalf("problems %v, want one naming the roster mirror", whats(rec.Problems))
	}
	p := rec.Problems[i]
	if strings.Contains(p.What+p.Fix, "secret-looking-detail") || p.Fix == "" {
		t.Errorf("problem %+v carries the error's text or no fix", p)
	}
	if _, err := status.NewProblem(p.What, p.Fix); err != nil {
		t.Errorf("the problem is not two lines of text: %v", err)
	}
	w.run(t)
	if len(log) != 2 {
		t.Errorf("beats %v, want the next tick to try again", log)
	}
}

func TestAHeldTeamLockBeatsNoMirror(t *testing.T) {
	var log []string
	w := newWorld(t, "alpha")
	w.mirror = &mirrorSeam{log: &log}
	w.locks.busy[id(t, "alpha")] = true
	w.run(t)
	if len(log) != 0 {
		t.Fatalf("beats %v while the team's lock was held by another", log)
	}
}

// A restore under way replaces the homeserver's data, so the tick writes nothing to it, as the
// failover step makes no switch then; the readers refuse the stale mirror meanwhile.
func TestARestoreUnderWayBeatsNoMirror(t *testing.T) {
	var log []string
	w := newWorld(t, "alpha")
	w.mirror = &mirrorSeam{log: &log}
	w.restores.state = interrupted()
	w.run(t)
	if len(log) != 0 {
		t.Fatalf("beats %v while a restore was recorded", log)
	}
}

// A switch made in a tick has its mirror written in the same tick, after it: the old coordinator's
// request stays actionable only until that beat.
func TestASwitchIsMirroredInTheSameTickAfterIt(t *testing.T) {
	var log []string
	w, sw, b := standbyWorld(t)
	w.failover = &loggedSwitch{log: &log, inner: sw}
	w.mirror = &mirrorSeam{log: &log}
	w.tick1(t, b)
	w.presence(t, "offline")
	for i := 1; i <= failover.AbsentAfter-1; i++ {
		w.tick1(t, b)
	}
	log = nil
	w.tick1(t, b)
	if len(sw.got) != 1 {
		t.Fatalf("decisions %+v, want the one switch", sw.got)
	}
	if got := strings.Join(log, ","); got != "switch,mirror alpha" {
		t.Fatalf("order %q, want the switch and then the mirror, in the one tick", got)
	}
}

func indexOfProblem(rec status.Record, prefix string) int {
	for i, p := range rec.Problems {
		if strings.HasPrefix(p.What, prefix) {
			return i
		}
	}
	return -1
}
