package health

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
)

// Plan 00002 Task 4.9: the host's failover switch is recorded by the timer's run and by nothing
// else, so an operator's verb in another environment can never flip what every roster derivation
// reads. A run that cannot record it fails before any team is ticked.
func TestRunAllRecordsTheHostSwitchOnceBeforeTheTeams(t *testing.T) {
	w := newWorld(t, "a1", "a2")
	calls := 0
	w.recordSwitch = func() error {
		calls++
		if w.units.inflight.Load() != 0 {
			t.Error("the switch was recorded while a team was being ticked")
		}
		return nil
	}
	if _, err := w.tick(t).RunAll(context.Background()); err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Fatalf("the switch was recorded %d times in one run, want once", calls)
	}
}

func TestRunAllRefusesWhenTheSwitchCannotBeRecorded(t *testing.T) {
	w := newWorld(t, "a1")
	w.recordSwitch = func() error { return errors.New("no status directory") }
	out, err := w.tick(t).RunAll(context.Background())
	if err == nil || !strings.Contains(err.Error(), "no status directory") {
		t.Fatalf("RunAll = %v, %v; want the recording failure", out, err)
	}
	if len(out) != 0 {
		t.Fatalf("a team was ticked after the switch failed to record: %+v", out)
	}
}

func TestTheOneTeamTickNeverRecordsTheSwitch(t *testing.T) {
	w := newWorld(t, "a1")
	w.recordSwitch = func() error {
		t.Error("an operator's one-team tick recorded the switch")
		return nil
	}
	id, err := paths.ParseTeamID("a1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.tick(t).One(context.Background(), id); err != nil {
		t.Fatal(err)
	}
}
