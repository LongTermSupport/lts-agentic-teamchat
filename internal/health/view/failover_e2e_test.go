package view

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	tcclock "github.com/LongTermSupport/lts-agentic-go-kit/clock"
	"github.com/LongTermSupport/lts-agentic-teamchat/declare"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/apply"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/failover"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/health"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/host"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/teamlock"
	"github.com/LongTermSupport/lts-agentic-teamchat/matrix"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
	"github.com/LongTermSupport/lts-agentic-teamchat/status"
)

// Plan 00002 Task 1.12 (DESIGN.md section 5, item 5): the coordinator failover end to end over the
// fake homeserver and one fake clock. The tick is the real one, given the real view over the fake
// homeserver and the real writer of the switch over the team's roster file; only the host's own
// parts (units, backups, probes) are stood in for, and none of them is read by the failover.

// tickClock is the tick's clock: a tick is a minute after the last.
type tickClock struct{ now time.Time }

func (c *tickClock) Now() time.Time                                   { return c.now }
func (c *tickClock) Sleep(ctx context.Context, _ time.Duration) error { return ctx.Err() }

type restUnits struct{ since time.Time }

func (u restUnits) State(context.Context, string) (health.UnitState, error) {
	return health.UnitState{Active: "active", Sub: "running", InvocationID: "inv1", ActiveSince: u.since}, nil
}
func (restUnits) Restart(context.Context, string) error { return nil }

type okProbe struct{}

func (okProbe) Probe(context.Context, paths.TeamID) error { return nil }

type oneBackup struct{ at time.Time }

func (b oneBackup) State(context.Context, paths.TeamID) (health.BackupState, error) {
	return health.BackupState{Newest: &status.Newest{ID: 3, TimeMS: b.at.UnixMilli()}, LastRun: status.RunOK}, nil
}

type noRestore struct{}

func (noRestore) State(context.Context, paths.TeamID) (health.RestoreState, error) {
	return health.RestoreState{}, nil
}

type roomy struct{}

func (roomy) Space() (int64, int64, error) { return 100 << 30, 200 << 30, nil }

type noGuests struct{}

func (noGuests) Probe(context.Context, paths.TeamID, string) (health.GuestProbe, error) {
	return health.GuestProbe{}, nil
}

type okAnnouncer struct{}

func (okAnnouncer) Disconnected(context.Context, paths.TeamID, string, paths.RunID, int64) (health.Notice, error) {
	return health.Notice{Posted: true}, nil
}

type noLeaf struct{}

func (noLeaf) Renew(context.Context, paths.TeamID, host.Terminator) (host.LeafRenewal, error) {
	return host.LeafRenewal{}, nil
}

type oneTeam struct{ id paths.TeamID }

func (o oneTeam) Stamped(context.Context) ([]health.Team, error) {
	return []health.Team{{ID: o.id, Name: "Alpha", Origin: status.OriginV2, AppliedMS: fixedNow().Add(-48 * time.Hour).UnixMilli()}}, nil
}
func (oneTeam) Stamp(context.Context, paths.TeamID) (bool, error) { return true, nil }

// fileLocks is the team lock, taken as the host's is, under a directory only its owner may use.
type fileLocks struct {
	dir string
	clk *tickClock
}

func (l fileLocks) TryLock(ctx context.Context, team paths.TeamID) (health.Releaser, error) {
	return teamlock.Take(ctx, l.dir, team, "health", 0, l.clk, teamlock.Unguarded)
}

// viewer is the view child's work done in this process: the team's three files read, and the
// homeserver asked, as of the tick's clock.
type viewer struct {
	w   *world
	clk *tickClock
}

func (v viewer) View(ctx context.Context, team paths.TeamID) (health.View, error) {
	in, err := Load(team, v.w.path(teamName), v.w.path(rosterName), v.w.path(roomsName))
	if err != nil {
		return health.View{}, err
	}
	in.Now = v.clk.Now
	in.Armed = true // the failover end-to-end runs with the host's switch on
	return Read(ctx, v.w.admin, in)
}

// switcher is the switch child's work done in this process: the real writer of the coordinator
// switch over the team's own files, keeping the decisions it was given.
type switcher struct {
	deps apply.Deps
	team declare.Team
	seen []failover.Decision
}

func (s *switcher) Apply(ctx context.Context, _ paths.TeamID, d failover.Decision) error {
	s.seen = append(s.seen, d)
	if d.Kind == failover.KindSetReturning || d.Kind == failover.KindWithdrawReturning {
		_, err := apply.RunReturning(ctx, s.deps, s.team, d.Kind == failover.KindSetReturning)
		return err
	}
	_, err := apply.RunSwitch(ctx, s.deps, s.team, apply.Switch{Demote: d.Switch.Demote, Promote: d.Switch.Promote})
	return err
}

// rig is the world with the real tick over it.
type rig struct {
	w    *world
	clk  *tickClock
	ms   int64
	sw   *switcher
	tick *health.Tick
	dir  string
}

func newRig(t *testing.T) *rig {
	t.Helper()
	w := newWorldOf(t, nil, withStandby)
	team, err := declare.DecodeTeamFile(mustRead(t, w.path(teamName)))
	if err != nil {
		t.Fatal(err)
	}
	g, err := declare.Approve(nil, w.in, nil)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	clk := &tickClock{now: fixedNow()}
	r := &rig{w: w, clk: clk, ms: 600_000, dir: dir}
	armedPath := w.path(armedName) // the world's host has its switch on: the roster names the failover
	r.sw = &switcher{
		team: team,
		deps: apply.Deps{Admin: w.admin, Approvals: approvals{"alpha": &g}, Now: clk.Now, RosterPath: w.path(rosterName), RoomsPath: w.path(roomsName), ArmedPath: armedPath},
	}
	id := alphaID(t)
	if err := os.MkdirAll(filepath.Join(dir, "status", id.String()), 0o700); err != nil {
		t.Fatal(err)
	}
	var timers matrix.Timers = tcclock.NewFake(0, fixedNow().UnixMilli())
	tick, err := health.New(health.Config{
		Clock: clk, Teams: oneTeam{id}, Units: restUnits{since: fixedNow().Add(-time.Hour)}, Prober: okProbe{},
		Viewer: viewer{w: w, clk: clk}, Backups: oneBackup{at: fixedNow().Add(-time.Hour)}, Restores: noRestore{}, Space: roomy{},
		Guests: noGuests{}, Announcer: okAnnouncer{}, Locks: fileLocks{dir: dir, clk: clk}, Leaves: noLeaf{},
		Reach: func(paths.TeamID) (host.Reach, error) { return host.Reach{}, nil }, Timers: timers,
		StatusPath:    func(team paths.TeamID) string { return filepath.Join(dir, "status", team.String(), "status.json") },
		LXCOnlinePath: func(team paths.TeamID) string { return filepath.Join(dir, "status", team.String(), "lxc-online.json") },
		GID:           -1,
		Failover:      r.sw, Boot: func() (string, int64, error) { return "boot-a", r.ms, nil }, Period: time.Minute,
		FailoverPath:  func(team paths.TeamID) string { return filepath.Join(dir, "status", team.String(), "failover.json") },
		FailoverGuard: func(paths.TeamID) error { return nil },
		Diag:          func(paths.TeamID, string, error) error { return nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	r.tick = tick
	return r
}

func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// next is one tick a minute after the last, and the outcome of the team's.
func (r *rig) next(t *testing.T) health.Outcome {
	t.Helper()
	r.clk.now = r.clk.now.Add(time.Minute)
	r.ms += time.Minute.Milliseconds()
	out, err := r.tick.RunAll(t.Context())
	if err != nil {
		t.Fatalf("RunAll: %v", err)
	}
	if len(out) != 1 || out[0].Result != health.ResultWritten {
		t.Fatalf("the tick's outcome %+v, want the team's record written", out)
	}
	return out[0]
}

// roster is the team's roster file as it stands.
func (r *rig) roster(t *testing.T) apply.RosterFile {
	t.Helper()
	f, err := apply.DecodeRosterFile(mustRead(t, r.w.path(rosterName)), alphaID(t))
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// record is the team's status record as the tick wrote it.
func (r *rig) record(t *testing.T) status.Record {
	t.Helper()
	rec, found, err := status.Read(filepath.Join(r.dir, "status", alphaID(t).String(), "status.json"), alphaID(t))
	if err != nil || !found {
		t.Fatalf("the status record: %v, found %v", err, found)
	}
	return rec
}

// A primary whose link has ended is replaced by its standby after ten absent readings, no sooner:
// the roster names the standby as the coordinator, the primary is a worker, the status record says
// nothing is wrong, and the switch was made by the writer that records it first.
func TestE2EAnAbsentPrimaryIsReplacedByItsStandbyAfterTenReadings(t *testing.T) {
	r := newRig(t)
	r.w.syncs(t, coord)
	r.w.syncs(t, worker)
	r.w.announce(t, worker) // a standby whose kit has posted no announce is not promoted
	r.next(t)               // the priming tick: a first tick has no earlier stamp and starts no run
	if got := r.roster(t).Coordinator; got != coord {
		t.Fatalf("the roster names %q before anything happened, want %q", got, coord)
	}
	// The primary's link ends cleanly, which sets it offline; the standby's keeps syncing.
	if _, err := r.w.seat(t, coord).Sync(t.Context(), matrix.SyncRequest{SetPresence: "offline"}); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= failover.AbsentAfter-1; i++ {
		r.w.syncs(t, worker)
		r.next(t)
		if got := r.roster(t).Coordinator; got != coord {
			t.Fatalf("the roster names %q after %d absent readings, want %q still", got, i, coord)
		}
	}
	r.w.syncs(t, worker)
	out := r.next(t)
	f := r.roster(t)
	if f.Coordinator != worker {
		t.Fatalf("the roster names %q after %d absent readings, want the standby %q", f.Coordinator, failover.AbsentAfter, worker)
	}
	if f.Pending != nil {
		t.Fatalf("the roster still records the switch as pending: %+v", f.Pending)
	}
	if len(r.sw.seen) != 1 || r.sw.seen[0].Kind != failover.KindSwitch || r.sw.seen[0].Reason != failover.ReasonPrimaryAbsent {
		t.Fatalf("the seam was given %+v, want one switch for an absent primary", r.sw.seen)
	}
	if out.Err != nil || len(r.record(t).Problems) != 0 {
		t.Fatalf("outcome %+v, problems %+v, want none", out, r.record(t).Problems)
	}
	if facts := r.w.read(t).Standby; facts == nil || facts.Acting != worker {
		t.Fatalf("the view says %+v acts, want the standby", facts)
	}
}

// tookOver is a rig whose primary was absent for AbsentAfter readings, so the standby acts.
func tookOver(t *testing.T) *rig {
	t.Helper()
	r := newRig(t)
	r.w.syncs(t, coord)
	r.w.syncs(t, worker)
	r.w.announce(t, worker)
	r.next(t)
	if _, err := r.w.seat(t, coord).Sync(t.Context(), matrix.SyncRequest{SetPresence: "offline"}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < failover.AbsentAfter; i++ {
		r.w.syncs(t, worker)
		r.next(t)
	}
	if got := r.roster(t).Coordinator; got != worker {
		t.Fatalf("the roster names %q, want the standby %q acting", got, worker)
	}
	r.sw.seen = nil
	return r
}

// present is one tick with both seats online.
func (r *rig) present(t *testing.T) {
	t.Helper()
	r.w.syncs(t, coord)
	r.w.syncs(t, worker)
	r.next(t)
}

// markerSet is a rig, taken over, whose primary has been back for PresentAfter readings.
func markerSet(t *testing.T) *rig {
	t.Helper()
	r := tookOver(t)
	for i := 1; i < failover.PresentAfter; i++ {
		r.present(t)
		if r.roster(t).Returning {
			t.Fatalf("the marker is set after %d readings, want it after %d", i, failover.PresentAfter)
		}
	}
	r.present(t)
	if f := r.roster(t); !f.Returning || f.Coordinator != worker {
		t.Fatalf("returning %v, acting %q, want the marker set and the stand-in acting", f.Returning, f.Coordinator)
	}
	if facts := r.w.read(t).Standby; facts == nil || !facts.Returning {
		t.Fatalf("the view says %+v, want the marker read", facts)
	}
	return r
}

// A primary that comes back is marked returning once it has been present for PresentAfter
// readings, the marker is in the roster the members follow, and when it has been present
// HandBackAfter readings the stand-in hands back: the primary acts again and the marker is cleared.
func TestE2EAReturningPrimaryIsHandedBackToAfterTheWait(t *testing.T) {
	r := markerSet(t)
	for i := failover.PresentAfter + 1; i < failover.HandBackAfter; i++ {
		r.present(t)
		if got := r.roster(t).Coordinator; got != worker {
			t.Fatalf("the roster names %q after %d present readings, want the stand-in still", got, i)
		}
	}
	r.present(t)
	if f := r.roster(t); f.Coordinator != coord || f.Returning {
		t.Fatalf("acting %q, returning %v, want the primary acting and no marker", f.Coordinator, f.Returning)
	}
	last := r.sw.seen[len(r.sw.seen)-1]
	if last.Kind != failover.KindSwitch || last.Reason != failover.ReasonPrimaryBack {
		t.Fatalf("the last decision %+v, want the hand-back", last)
	}
}

// A primary that goes absent again before the wait ends has its marker withdrawn, and the stand-in
// keeps acting.
func TestE2EAMarkerIsWithdrawnWhenThePrimaryLeavesAgain(t *testing.T) {
	r := markerSet(t)
	if _, err := r.w.seat(t, coord).Sync(t.Context(), matrix.SyncRequest{SetPresence: "offline"}); err != nil {
		t.Fatal(err)
	}
	r.w.syncs(t, worker)
	r.next(t)
	if f := r.roster(t); f.Returning || f.Coordinator != worker {
		t.Fatalf("returning %v, acting %q, want the marker withdrawn and the stand-in acting", f.Returning, f.Coordinator)
	}
}
