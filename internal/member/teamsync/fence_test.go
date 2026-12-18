package teamsync

import (
	"net/http"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/matrix/fakehs"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/team"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// fencedTeam starts the member's team with its roster declaring a standby, the member the
// coordinator when asCoordinator, the first long-poll waiting, and fails every sync after it
// for the next times answers.
func (w *world) fencedTeam(t *testing.T, asCoordinator bool, times int) *running {
	t.Helper()
	if asCoordinator {
		w.promoteStandby(me)
	}
	tm := w.newTeam()
	reports, meta := watchSideRooms(tm)
	r := w.startTeam(tm)
	w.batch()
	r.poll(t)
	sideRoomsSettled(t, tm, reports, meta)
	if asCoordinator {
		w.waitHealth(func(h team.Health) bool { return h.Role == proto.RoleCoordinator && h.StandbyDeclared })
	} else {
		w.waitHealth(func(h team.Health) bool { return h.Role == proto.RoleWorker && h.Verified })
	}
	check(t, w.clk.AwaitDue(t.Context(), longPoll))
	w.srv.Inject(fakehs.Fault{Method: http.MethodGet, Path: "/sync", Status: http.StatusBadGateway, Body: []byte(`{}`), Times: times})
	w.clk.Advance(longPoll)
	r.poll(t)
	return r
}

// Plan 00002 Task 1.8c: a coordinator whose sync has failed for proto.FenceAfter, on a team that
// declares a standby, is fenced; the fence ends when a sync answer is handled; a seat that is not
// the coordinator is never fenced. The host's failover switch is no input of the fence: a member
// never sees it, so the fence arms on the declaration alone, as docs/coordinator-failover.md warns,
// and this test pins that until the fence is gated on the switch.
func TestACoordinatorWhoseSyncFailsPastTheFenceIsFenced(t *testing.T) {
	w := newWorld(t)
	r := w.fencedTeam(t, true, 40)
	var elapsed time.Duration
	for elapsed < proto.FenceAfter+2*maxBackoff {
		d := r.wait(t)
		if got, want := w.eng.lastHealth().Fenced, elapsed >= proto.FenceAfter; got != want {
			t.Fatalf("after %s of failure Fenced = %t, want %t", elapsed, got, want)
		}
		elapsed += d
		w.clk.Advance(d)
	}
}

func TestAFenceEndsWhenSyncAnswers(t *testing.T) {
	w := newWorld(t)
	r := w.fencedTeam(t, true, 20)
	var elapsed time.Duration
	for range 20 {
		d := r.wait(t)
		elapsed += d
		w.clk.Advance(d)
	}
	if elapsed < proto.FenceAfter {
		t.Fatalf("only %s of failure was driven", elapsed)
	}
	if !w.eng.lastHealth().Fenced {
		t.Fatal("not fenced before the sync answered")
	}
	r.poll(t)
	check(t, w.clk.AwaitDue(t.Context(), longPoll))
	w.clk.Advance(longPoll)
	w.waitHealth(func(h team.Health) bool { return !h.Fenced && !h.Down })
}

func TestASeatThatIsNotTheCoordinatorIsNeverFenced(t *testing.T) {
	w := newWorld(t)
	r := w.fencedTeam(t, false, 30)
	var elapsed time.Duration
	for elapsed < proto.FenceAfter+2*maxBackoff {
		d := r.wait(t)
		if w.eng.lastHealth().Fenced {
			t.Fatalf("a worker is fenced after %s", elapsed)
		}
		elapsed += d
		w.clk.Advance(d)
	}
}
