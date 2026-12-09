package lxc

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/declare"
	"github.com/LongTermSupport/lts-agentic-teamchat/duty"
	"github.com/LongTermSupport/lts-agentic-teamchat/host/lxc/lxcstate"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/host/lxc/lxccmd"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
)

// farWorld is a host that runs no team, with one container holding the one seat of a team
// served on another machine (issue 70).
func farWorld(t *testing.T) *world {
	t.Helper()
	w := newWorld(t)
	w.addBox("c1")
	m := w.member("far", "c1")
	m.Remote = true
	w.decl = declare.Declaration{
		Served: []declare.ServedTeam{{ID: mustTeam(t, "far"), State: declare.StatePresent, Route: "host-a"}},
		LXC:    []declare.LXCMember{m},
	}
	w.approveAll()
	placeBundle(t, w, "far")
	return w
}

// bundlePath is where the seat of team in c1 keeps its placed bundle, under the seat user's home.
func bundlePath(t *testing.T, team string) string {
	t.Helper()
	k := seatID(t, team).Key()
	layout, err := paths.LXCLayout("/srv/agent1", paths.GuestRuntimeDir(k), k)
	if err != nil {
		t.Fatal(err)
	}
	return layout.Seat(mustTeam(t, team)).Bundle()
}

// placeBundle puts a bundle where the seat of team in c1 keeps one, as the team's own machine did.
func placeBundle(t *testing.T, w *world, team string) {
	t.Helper()
	writeTree(t, w.lxc.boxes["c1"].dir, map[string]string{strings.TrimPrefix(bundlePath(t, team), "/"): `{"bundle":"placed"}`})
}

func farEntry(t *testing.T, w *world) lxcstate.Entry {
	t.Helper()
	rec, found, err := lxcstate.ReadRecord(w.host, mustTeam(t, "far"))
	if err != nil {
		t.Fatal(err)
	}
	if !found {
		t.Fatal("the remote team has no record")
	}
	e, ok := rec.Find(mustBox(t, "c1"), checkout, 1)
	if !ok {
		t.Fatal("no record entry of the remote team's seat")
	}
	return e
}

// A remote team's seat is adopted: its unit is placed and its seat recorded joined, with no
// roster, no team approval, no install stamp and no guest check, since this host runs none of them.
func TestPresentAdoptsAMemberOfATeamServedElsewhere(t *testing.T) {
	w := farWorld(t)
	w.unstamped = map[string]bool{"far": true}
	r, err := w.apply(PhasePresent)
	if err != nil {
		t.Fatal(err)
	}
	if len(w.roster.joins) != 0 {
		t.Errorf("the roster of a team this host does not run was joined: %v", w.roster.joins)
	}
	for _, v := range w.lxc.verbs() {
		if strings.HasSuffix(v, "guest check") || strings.HasSuffix(v, "guest place-bundle") {
			t.Errorf("a remote seat took %q", v)
		}
	}
	if e := farEntry(t, w); e.Status != lxcstate.StatusJoined || e.Handle != firstHandle {
		t.Errorf("the entry = %+v, want joined as %s", e, firstHandle)
	}
	if text, ok := guestFile(t, w.lxc.boxes["c1"], unitFileOf(t, "far")); !ok || !strings.Contains(text, "Group=agents") {
		t.Errorf("unit %q", text)
	}
	if !slices.Equal(w.bus.calls, []string{"Reload"}) {
		t.Errorf("systemd %v", w.bus.calls)
	}
	if len(w.refresh) != 0 {
		t.Errorf("a status refresh for a team this host does not run: %v", w.refresh)
	}
	if !slices.ContainsFunc(r.Lines, func(l Line) bool {
		return l.Kind == Changed && l.Team.String() == "far" && strings.HasPrefix(l.Why, "unit placed")
	}) {
		t.Errorf("no CHANGED line of team far says its unit was placed: %v", r.Lines)
	}
}

// A remote seat whose bundle is not in the guest is held back by name, not recorded joined: the
// machine that runs its team has not placed one, and this host cannot.
func TestAdoptRefusesASeatWithNoBundleInTheGuest(t *testing.T) {
	w := farWorld(t)
	if err := os.Remove(filepath.Join(w.lxc.boxes["c1"].dir, bundlePath(t, "far"))); err != nil {
		t.Fatal(err)
	}
	_, err := w.apply(PhasePresent)
	if err == nil || !strings.Contains(err.Error(), "bundle") || !strings.Contains(err.Error(), "far") {
		t.Fatalf("err %v, want a refusal naming the bundle and the team", err)
	}
	rec, found, rerr := lxcstate.ReadRecord(w.host, mustTeam(t, "far"))
	if rerr != nil {
		t.Fatal(rerr)
	}
	if e, ok := rec.Find(mustBox(t, "c1"), checkout, 1); found && ok && e.Status == lxcstate.StatusJoined {
		t.Fatalf("the entry = %+v, want it not joined", e)
	}
}

func farDutyOf(t *testing.T, w *world) duty.Duty {
	t.Helper()
	if _, err := w.apply(PhasePresent); err != nil {
		t.Fatal(err)
	}
	cp, found, err := lxcstate.ReadCopy(w.host, mustBox(t, "c1"), seatID(t, "far"))
	if err != nil || !found || len(cp.Seats) != 1 {
		t.Fatalf("copy %+v found %v err %v", cp, found, err)
	}
	return cp.Seats[0].Duty
}

// A remote seat declared liaison in its served entry keeps that duty in the host copy.
func TestAdoptedSeatKeepsTheDutyItsServedEntryDeclares(t *testing.T) {
	w := farWorld(t)
	w.decl.Served[0].Coordinator = "repo.2+desk.podman"
	w.decl.Served[0].Duties = map[string]duty.Duty{firstHandle: duty.Liaison}
	if got := farDutyOf(t, w); got != duty.Liaison {
		t.Fatalf("duty = %q, want liaison", got)
	}
}

// A remote seat with no declared duty is a worker.
func TestAdoptedSeatWithNoDutiesIsAWorker(t *testing.T) {
	w := farWorld(t)
	if got := farDutyOf(t, w); got != duty.Worker && got != "" {
		t.Fatalf("duty = %q, want worker", got)
	}
}

// The absent phase has nothing to take off a team it does not run: the seat stays as it is.
func TestAbsentLeavesAMemberOfATeamServedElsewhereAlone(t *testing.T) {
	w := farWorld(t)
	if _, err := w.apply(PhasePresent); err != nil {
		t.Fatal(err)
	}
	w.lxc.calls, w.bus.calls, w.roster.joins = nil, nil, nil
	if _, err := w.apply(PhaseAbsent); err != nil {
		t.Fatal(err)
	}
	if len(w.lxc.calls) != 0 || len(w.bus.calls) != 0 {
		t.Errorf("the absent phase touched a remote seat: %v %v", w.lxc.verbs(), w.bus.calls)
	}
	if e := farEntry(t, w); e.Status != lxcstate.StatusJoined {
		t.Errorf("the entry = %+v", e)
	}
}

// A remote member declared absent is refused by name rather than dropped: taking a seat off a team
// this host does not run is not built.
func TestARemoteMemberDeclaredAbsentIsRefusedByName(t *testing.T) {
	w := farWorld(t)
	w.decl.LXC[0].State = declare.StateAbsent
	for _, phase := range []Phase{PhasePresent, PhaseAbsent} {
		_, err := w.apply(phase)
		if err == nil || !strings.Contains(err.Error(), "far") || !strings.Contains(err.Error(), "served on another machine") {
			t.Errorf("phase %s: %v, want a refusal naming the team", phase, err)
		}
	}
}

// Task 2.3: after a boot the adopted seat's container is brought back from the record alone. The
// boot verbs read the running record and the containers, never a team, so a host that runs no team
// at all restores it.
func TestBootRestoresAnAdoptedSeatWithNoLocalTeam(t *testing.T) {
	w := farWorld(t)
	if _, err := w.apply(PhasePresent); err != nil {
		t.Fatal(err)
	}
	w.lxc.boxes["c1"].state = lxccmd.Running
	if _, err := RecordRunning(context.Background(), w.deps()); err != nil {
		t.Fatal(err)
	}
	w.lxc.boxes["c1"].state = lxccmd.Stopped
	lines, err := StartRecorded(context.Background(), w.deps())
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"STARTED\tc1\t"}; !slices.Equal(lineTexts(lines), want) || BootRefusals(lines) != 0 {
		t.Fatalf("lines %q, want %q", lineTexts(lines), want)
	}
	if !slices.Equal(w.units.started, []string{"lxc@c1.service"}) {
		t.Fatalf("started %v", w.units.started)
	}
	// The container is back; the seat's session is up and live, then recorded, then down and
	// reconciled: the session is restored from the records, with no local team.
	seat := "c1/" + keyOf(t, "far").String()
	w.lxc.boxes["c1"].state = lxccmd.Running
	release := holdSeatOf(t, w.lxc.boxes["c1"], "far", lockRecord)
	got, err := RecordStarted(context.Background(), w.deps())
	if err != nil || len(got) != 1 || got[0].String() != "ADDED\t"+seat {
		t.Fatalf("record-started %v %v, want ADDED %s", got, err, seat)
	}
	release()
	w.bus.calls = nil
	recon, err := Reconcile(context.Background(), w.deps(), nil)
	if err != nil || len(recon) != 1 || recon[0].String() != "STARTED\t"+seat+"\t" || Refused(recon) != 0 {
		t.Fatalf("reconcile %v %v, want STARTED %s", recon, err, seat)
	}
	if !slices.Equal(w.bus.calls, []string{"ResetFailed " + unitOf(t, "far"), "Start " + unitOf(t, "far")}) {
		t.Fatalf("systemd %v", w.bus.calls)
	}
}

// A remote seat whose record says its bundle was never placed is not recorded joined: this host
// cannot reissue a bundle of a team it does not run, so the seat is refused by name and its
// record is left as it was.
func TestAdoptRefusesASeatWhoseBundleWasNeverPlaced(t *testing.T) {
	w := farWorld(t)
	if _, err := w.apply(PhasePresent); err != nil {
		t.Fatal(err)
	}
	e := farEntry(t, w)
	e.Status, e.Why = lxcstate.StatusDeferred, whyBundleFailed
	rec, _, err := lxcstate.ReadRecord(w.host, mustTeam(t, "far"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lxcstate.WriteRecord(w.host, rec.Set(e, 1), w.deps().OwnerGID); err != nil {
		t.Fatal(err)
	}
	_, err = w.apply(PhasePresent)
	if err == nil || !strings.Contains(err.Error(), "bundle") || !strings.Contains(err.Error(), "far") {
		t.Fatalf("err %v, want a refusal naming the bundle and the team", err)
	}
	if got := farEntry(t, w); got.Status != lxcstate.StatusDeferred || got.Why != whyBundleFailed {
		t.Fatalf("the entry = %+v, want it left deferred with %q", got, whyBundleFailed)
	}
}

// A remote seat's container must be on the host bridge and have an address, as any seat's must:
// those two facts need no team's networks. The seat is refused by name and not recorded joined.
func TestAdoptRefusesARemoteSeatOffTheBridge(t *testing.T) {
	w := farWorld(t)
	w.lxc.boxes["c1"].cfg["lxc.net.0.link"] = "virbr0"
	r, err := w.apply(PhasePresent)
	if err == nil && !slices.ContainsFunc(r.Lines, func(l Line) bool { return l.Team.String() == "far" && strings.Contains(l.Why, "bridge") }) {
		t.Fatalf("no refusal naming the bridge: %v", r.Lines)
	}
	rec, found, rerr := lxcstate.ReadRecord(w.host, mustTeam(t, "far"))
	if rerr != nil {
		t.Fatal(rerr)
	}
	if e, ok := rec.Find(mustBox(t, "c1"), checkout, 1); found && ok && e.Status == lxcstate.StatusJoined {
		t.Fatalf("the entry = %+v, want it not joined", e)
	}
}

// mixedWorld is a host that runs team t1 in container c2 and holds one seat of team far, served on
// another machine, in container c1.
func mixedWorld(t *testing.T) *world {
	t.Helper()
	w := farWorld(t)
	w.addBox("c2")
	w.decl.Teams = []declare.Team{w.team("t1")}
	w.decl.LXC = append(w.decl.LXC, w.member("t1", "c2"))
	w.approveAll()
	return w
}

// farRecorded is whether team far has a record entry of its seat, and localRecorded the same of
// t1's seat in c2.
func farRecorded(t *testing.T, w *world) bool {
	t.Helper()
	rec, _, err := lxcstate.ReadRecord(w.host, mustTeam(t, "far"))
	if err != nil {
		t.Fatal(err)
	}
	_, ok := rec.Find(mustBox(t, "c1"), checkout, 1)
	return ok
}

func localRecorded(t *testing.T, w *world) bool {
	t.Helper()
	_, ok := w.record().Find(mustBox(t, "c2"), checkout, 1)
	return ok
}

// A host that runs one team and holds a seat of another applies both.
func TestAMixedHostAppliesItsLocalAndItsRemoteTeam(t *testing.T) {
	w := mixedWorld(t)
	if _, err := w.apply(PhasePresent); err != nil {
		t.Fatal(err)
	}
	if e := farEntry(t, w); e.Status != lxcstate.StatusJoined {
		t.Errorf("the remote seat = %+v", e)
	}
	if !localRecorded(t, w) {
		t.Error("the local seat has no record entry")
	}
	if len(w.roster.joins) != 1 {
		t.Errorf("roster joins %v, want the local team's only", w.roster.joins)
	}
}

// --only-teams naming the remote team leaves the local team alone.
func TestOnlyTeamsNamingTheRemoteTeamLeavesTheLocalTeamAlone(t *testing.T) {
	w := mixedWorld(t)
	if _, err := w.apply(PhasePresent, "far"); err != nil {
		t.Fatal(err)
	}
	if !farRecorded(t, w) || localRecorded(t, w) || len(w.roster.joins) != 0 {
		t.Errorf("remote recorded %v, local recorded %v, joins %v", farRecorded(t, w), localRecorded(t, w), w.roster.joins)
	}
}

// --only-teams naming only the local team leaves the remote seat alone.
func TestOnlyTeamsNamingTheLocalTeamLeavesTheRemoteSeatAlone(t *testing.T) {
	w := mixedWorld(t)
	if _, err := w.apply(PhasePresent, "t1"); err != nil {
		t.Fatal(err)
	}
	if farRecorded(t, w) || !localRecorded(t, w) {
		t.Errorf("remote recorded %v, local recorded %v", farRecorded(t, w), localRecorded(t, w))
	}
}

// --member naming a remote seat applies that seat and no other.
func TestMemberNamingARemoteSeatAppliesThatSeatOnly(t *testing.T) {
	w := mixedWorld(t)
	w.members = []Target{{Container: mustBox(t, "c1"), Key: keyOf(t, "far")}}
	if _, err := w.apply(PhasePresent); err != nil {
		t.Fatal(err)
	}
	if e := farEntry(t, w); e.Status != lxcstate.StatusJoined || localRecorded(t, w) {
		t.Errorf("the remote seat = %+v, local recorded %v", e, localRecorded(t, w))
	}
}

// A remote seat declared absent refuses only a run that reaches it: --only-teams or --member that
// leave it out do not.
func TestARemoteAbsentSeatRefusesOnlyTheRunsThatReachIt(t *testing.T) {
	far := Target{Container: mustBox(t, "c1"), Key: keyOf(t, "far")}
	local := Target{Container: mustBox(t, "c2"), Key: keyOf(t, "t1")}
	for _, tc := range []struct {
		name    string
		only    []string
		members []Target
		refused bool
	}{
		{"every team", nil, nil, true},
		{"only-teams names the remote team", []string{"far"}, nil, true},
		{"only-teams names the local team", []string{"t1"}, nil, false},
		{"member names the remote seat", nil, []Target{far}, true},
		{"member names the local seat", nil, []Target{local}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := mixedWorld(t)
			w.decl.LXC[0].State = declare.StateAbsent
			w.members = tc.members
			_, err := w.apply(PhasePresent, tc.only...)
			if tc.refused {
				if err == nil || !strings.Contains(err.Error(), "far") || !strings.Contains(err.Error(), "served on another machine") {
					t.Fatalf("err %v, want a refusal naming the team", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
		})
	}
}
