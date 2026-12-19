package health

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/failover"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
	"github.com/LongTermSupport/lts-agentic-teamchat/status"
)

// Plan 00002 Task 1.5: with a standby declared and the failover seam configured, the tick takes
// one reading of the declared coordinator and of its standby a run, keeps the runs in its own file,
// decides with failover.Decide and hands a decision to the seam under the team lock. With no seam
// it reads nothing and decides nothing.

const (
	primarySeat = "web.1+desk.podman"
	standbySeat = "web.3+desk.podman"
)

// switcher is the failover seam: it keeps the decisions it was given, and fails when told to.
type switcher struct {
	got []failover.Decision
	err error
}

func (s *switcher) Apply(_ context.Context, _ paths.TeamID, d failover.Decision) error {
	s.got = append(s.got, d)
	return s.err
}

// boot is the host's boot clock: the boot, and the milliseconds since it began.
type boot struct {
	id string
	ms int64
}

func (b *boot) read() (string, int64, error) { return b.id, b.ms, nil }

// standbyWorld is a team that declares a standby, with the seam configured.
func standbyWorld(t *testing.T) (*world, *switcher, *boot) {
	t.Helper()
	w := newWorld(t, "alpha")
	sw, b := &switcher{}, &boot{id: "boot-a", ms: 600_000}
	w.failover, w.boot = sw, b
	w.viewer.view.Standby = &StandbyFacts{Primary: primarySeat, Standby: standbySeat, Acting: primarySeat}
	w.viewer.view.Announced = []string{standbySeat}
	w.presence(t, "online")
	// The first tick has no earlier stamp, so it is a break and starts no run: it is the priming
	// tick, and every test begins after it.
	w.tick1(t, b)
	w.primed = w.failoverBytes(t)
	return w, sw, b
}

func (w *world) failoverBytes(t *testing.T) []byte {
	t.Helper()
	raw, err := os.ReadFile(w.failoverFile())
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// keptAsPrimed fails when the runs file is not as the priming tick left it.
func (w *world) keptAsPrimed(t *testing.T, when string) {
	t.Helper()
	if got := w.failoverBytes(t); !bytes.Equal(got, w.primed) {
		t.Fatalf("the runs file changed %s: %s, was %s", when, got, w.primed)
	}
}

// presence sets what the view reports of the primary, the standby being online; "" leaves the
// primary out of the view (unknown).
func (w *world) presence(t *testing.T, primary string) {
	t.Helper()
	p := map[string]string{standbySeat: "online"}
	if primary != "" {
		p[primarySeat] = primary
	}
	w.viewer.view.Presence = p
}

// tick1 runs one tick a minute after the last.
func (w *world) tick1(t *testing.T, b *boot) []Outcome {
	t.Helper()
	b.ms += time.Minute.Milliseconds()
	w.clock.advance(time.Minute)
	return w.run(t)
}

func (w *world) failoverFile() string { return filepath.Join(w.dir, "alpha", "failover.json") }

func TestNoFailoverSeamDecidesNothing(t *testing.T) {
	w, sw, b := standbyWorld(t)
	w.failover = nil
	w.presence(t, "offline")
	for range 15 {
		w.tick1(t, b)
	}
	if len(sw.got) != 0 {
		t.Fatalf("decisions %+v with no seam", sw.got)
	}
	w.keptAsPrimed(t, "with no seam")
}

func TestATeamWithNoStandbyDecidesNothing(t *testing.T) {
	w, sw, b := standbyWorld(t)
	w.viewer.view.Standby = nil
	w.presence(t, "offline")
	for range 15 {
		w.tick1(t, b)
	}
	if len(sw.got) != 0 {
		t.Fatalf("decisions %+v for a team with no standby", sw.got)
	}
}

func TestTheStandbyTakesOverAfterTenReadings(t *testing.T) {
	w, sw, b := standbyWorld(t)
	w.tick1(t, b)
	w.presence(t, "offline")
	for i := 1; i <= failover.AbsentAfter-1; i++ {
		w.tick1(t, b)
		if len(sw.got) != 0 {
			t.Fatalf("a switch after %d readings: %+v", i, sw.got)
		}
	}
	w.tick1(t, b)
	want := failover.Decision{
		Kind: failover.KindSwitch, Reason: failover.ReasonPrimaryAbsent,
		Switch: failover.Switch{Demote: primarySeat, Promote: standbySeat},
	}
	if len(sw.got) != 1 || sw.got[0] != want {
		t.Fatalf("decisions %+v, want one: %+v", sw.got, want)
	}
}

// Plan 00002 Task 1.6a: a standby with no fresh kit announce runs a kit the host cannot tell stands
// in, or one restarted onto a kit that posts none; it is never promoted, however long the primary is
// absent, and the standby that announces again is promoted at once on the same absence.
func TestAStandbyWithNoFreshAnnounceIsNotPromoted(t *testing.T) {
	w, sw, b := standbyWorld(t)
	w.tick1(t, b)
	w.viewer.view.Announced = nil
	w.presence(t, "offline")
	for range failover.AbsentAfter + 5 {
		w.tick1(t, b)
	}
	if len(sw.got) != 0 {
		t.Fatalf("a standby with no announce was promoted: %+v", sw.got)
	}
	w.viewer.view.Announced = []string{standbySeat}
	w.tick1(t, b)
	if len(sw.got) != 1 || sw.got[0].Switch.Promote != standbySeat {
		t.Fatalf("decisions %+v, want the standby promoted once it announces", sw.got)
	}
}

// Plan 00002 Task 4.4: a declared standby the tick cannot use is a problem of the team's record, not
// a silence the owner reads as protection. It clears when the standby can be used.
const (
	noAnnounceProblem  = "the declared standby has no fresh kit announce, so it will not be promoted"
	goneStandbyProblem = "the declared standby is not an enrolled seat, so it cannot be promoted"
)

func TestAStandbyWithNoFreshAnnounceIsAProblemUntilItAnnounces(t *testing.T) {
	w, _, b := standbyWorld(t)
	w.tick1(t, b)
	if hasProblem(w.record(t, "alpha"), noAnnounceProblem) {
		t.Fatalf("a standby that announced is a problem: %v", whats(w.record(t, "alpha").Problems))
	}
	w.viewer.view.Announced = nil
	w.tick1(t, b)
	if !hasProblem(w.record(t, "alpha"), noAnnounceProblem) {
		t.Fatalf("problems %v, want the missing announce named", whats(w.record(t, "alpha").Problems))
	}
	w.viewer.view.Announced = []string{standbySeat}
	w.tick1(t, b)
	if hasProblem(w.record(t, "alpha"), noAnnounceProblem) {
		t.Fatalf("the problem stayed after the standby announced: %v", whats(w.record(t, "alpha").Problems))
	}
}

func TestAStandbyThatIsNotAnEnrolledSeatIsAProblem(t *testing.T) {
	w, _, b := standbyWorld(t)
	w.viewer.view.Standby.StandbyGone = true
	w.tick1(t, b)
	if !hasProblem(w.record(t, "alpha"), goneStandbyProblem) {
		t.Fatalf("problems %v, want the unusable standby named", whats(w.record(t, "alpha").Problems))
	}
}

// Plan 00002 Task 4.5: an acting coordinator that is absent with no declared seat able to take over
// is a problem of the team's record from the reading that makes it absent, and it clears with it.
const uncoveredProblem = "the acting coordinator is absent and the declared standby cannot take over"

func TestAnAbsentCoordinatorWithNoStandbyToTakeOverIsAProblem(t *testing.T) {
	w, sw, b := standbyWorld(t)
	w.viewer.view.Standby.StandbyGone = true
	w.presence(t, "offline")
	for range failover.AbsentAfter - 1 {
		w.tick1(t, b)
	}
	if hasProblem(w.record(t, "alpha"), uncoveredProblem) {
		t.Fatalf("a coordinator not yet absent is a problem: %v", whats(w.record(t, "alpha").Problems))
	}
	w.tick1(t, b)
	if !hasProblem(w.record(t, "alpha"), uncoveredProblem) || len(sw.got) != 0 {
		t.Fatalf("decisions %+v, problems %v, want the uncovered team named and no switch", sw.got, whats(w.record(t, "alpha").Problems))
	}
}

func TestAnAbsentCoordinatorWithAStandbyToTakeOverIsNoProblem(t *testing.T) {
	w, _, b := standbyWorld(t)
	w.presence(t, "offline")
	for range failover.AbsentAfter + 1 {
		w.tick1(t, b)
	}
	if hasProblem(w.record(t, "alpha"), uncoveredProblem) {
		t.Fatalf("a coordinator the standby takes over from is a problem: %v", whats(w.record(t, "alpha").Problems))
	}
}

func TestAnActingStandbyWithNoAnnounceIsNoProblem(t *testing.T) {
	w, _, b := standbyWorld(t)
	w.viewer.view.Standby.Acting = standbySeat
	w.viewer.view.Announced = nil
	w.tick1(t, b)
	if hasProblem(w.record(t, "alpha"), noAnnounceProblem) {
		t.Fatalf("a standby already acting is a problem for its announce: %v", whats(w.record(t, "alpha").Problems))
	}
}

// An announce of the primary alone is no announce of the standby.
func TestTheStandbyIsNotPromotedOnThePrimarysAnnounce(t *testing.T) {
	w, sw, b := standbyWorld(t)
	w.viewer.view.Announced = []string{primarySeat}
	w.presence(t, "offline")
	for range failover.AbsentAfter + 2 {
		w.tick1(t, b)
	}
	if len(sw.got) != 0 {
		t.Fatalf("decisions %+v on the primary's announce", sw.got)
	}
}

func TestAnIdlePrimaryReadsAsNotOnline(t *testing.T) {
	w, sw, b := standbyWorld(t)
	w.presence(t, "unavailable")
	for range failover.AbsentAfter {
		w.tick1(t, b)
	}
	if len(sw.got) != 1 {
		t.Fatalf("decisions %+v, want the takeover", sw.got)
	}
}

func TestAnUnknownReadingEndsTheRun(t *testing.T) {
	w, sw, b := standbyWorld(t)
	w.presence(t, "offline")
	for range failover.AbsentAfter - 1 {
		w.tick1(t, b)
	}
	w.presence(t, "")
	w.tick1(t, b)
	w.presence(t, "offline")
	w.tick1(t, b)
	if len(sw.got) != 0 {
		t.Fatalf("a switch after an unknown reading: %+v", sw.got)
	}
}

func TestAGapOfMoreThanThreePeriodsEndsTheRuns(t *testing.T) {
	w, sw, b := standbyWorld(t)
	w.presence(t, "offline")
	for range failover.AbsentAfter - 1 {
		w.tick1(t, b)
	}
	b.ms += 4 * time.Minute.Milliseconds()
	w.tick1(t, b)
	if len(sw.got) != 0 {
		t.Fatalf("a switch across a gap: %+v", sw.got)
	}
}

func TestANewBootEndsTheRuns(t *testing.T) {
	w, sw, b := standbyWorld(t)
	w.presence(t, "offline")
	for range failover.AbsentAfter - 1 {
		w.tick1(t, b)
	}
	b.id = "boot-b"
	w.tick1(t, b)
	if len(sw.got) != 0 {
		t.Fatalf("a switch across a boot: %+v", sw.got)
	}
}

func TestARestartedHomeserverEndsTheRuns(t *testing.T) {
	w, sw, b := standbyWorld(t)
	w.presence(t, "offline")
	for range failover.AbsentAfter - 1 {
		w.tick1(t, b)
	}
	w.units.states = []UnitState{{Active: "active", Sub: "running", InvocationID: "inv2", ActiveSince: w.clock.Now()}}
	w.tick1(t, b)
	if len(sw.got) != 0 {
		t.Fatalf("a switch across a homeserver restart: %+v", sw.got)
	}
}

const noStartProblem = "the homeserver's start time cannot be read, so a restart of it would not be seen"

// Plan 00002 Task 4.8: a homeserver start the tick cannot read is a problem and decides nothing, as
// it would be stored as zero, and a restart would not show against it.
func TestAnUnreadableHomeserverStartIsAProblemAndMakesNoSwitch(t *testing.T) {
	w, sw, b := standbyWorld(t)
	w.presence(t, "offline")
	w.units.states = []UnitState{{Active: "active", Sub: "running", InvocationID: "inv1"}}
	for range failover.AbsentAfter + 2 {
		w.tick1(t, b)
	}
	if !hasProblem(w.record(t, "alpha"), noStartProblem) || len(sw.got) != 0 {
		t.Fatalf("decisions %+v, problems %v, want the unreadable start named and no switch", sw.got, whats(w.record(t, "alpha").Problems))
	}
	w.units.states = []UnitState{{Active: "active", Sub: "running", InvocationID: "inv1", ActiveSince: w.clock.Now()}}
	w.tick1(t, b)
	if hasProblem(w.record(t, "alpha"), noStartProblem) {
		t.Fatalf("a readable start is still a problem: %v", whats(w.record(t, "alpha").Problems))
	}
}

func TestARecordedRestoreMakesNoSwitch(t *testing.T) {
	w, sw, b := standbyWorld(t)
	w.restores.state = RestoreState{Restore: &status.Restore{}, Problem: status.Problem{What: "a restore is recorded", Fix: "x"}}
	w.presence(t, "offline")
	for range failover.AbsentAfter + 2 {
		w.tick1(t, b)
	}
	if len(sw.got) != 0 {
		t.Fatalf("a switch during a restore: %+v", sw.got)
	}
	w.keptAsPrimed(t, "during a restore")
}

func TestABusyLockMakesNoSwitchAndKeepsNoRun(t *testing.T) {
	w, sw, b := standbyWorld(t)
	w.presence(t, "offline")
	w.locks.busy[id(t, "alpha")] = true
	for range failover.AbsentAfter + 2 {
		out := w.tick1(t, b)
		if out[0].Result != ResultDropped {
			t.Fatalf("outcome %+v, want dropped", out[0])
		}
	}
	if len(sw.got) != 0 {
		t.Fatalf("a switch without the lock: %+v", sw.got)
	}
	w.keptAsPrimed(t, "without the lock")
}

func TestAFailedSwitchIsAProblemAndIsTriedAgain(t *testing.T) {
	w, sw, b := standbyWorld(t)
	w.presence(t, "offline")
	sw.err = errors.New("the child could not write the roster")
	for range failover.AbsentAfter {
		w.tick1(t, b)
	}
	if len(sw.got) != 1 || !hasProblem(w.record(t, "alpha"), "the coordinator switch could not be made") {
		t.Fatalf("decisions %+v, problems %v", sw.got, whats(w.record(t, "alpha").Problems))
	}
	sw.err = nil
	w.tick1(t, b)
	if len(sw.got) != 2 || sw.got[1] != sw.got[0] {
		t.Fatalf("the next tick did not try the same switch again: %+v", sw.got)
	}
	w.tick1(t, b)
	if len(sw.got) != 2 {
		t.Fatalf("a third try after the switch was made: %+v", sw.got)
	}
}

func TestACorruptRunsFileIsAProblemAndMakesNoSwitch(t *testing.T) {
	w, sw, b := standbyWorld(t)
	w.presence(t, "offline")
	if err := os.WriteFile(w.failoverFile(), []byte(`{"v":9}`), 0o600); err != nil {
		t.Fatal(err)
	}
	for range failover.AbsentAfter + 2 {
		w.tick1(t, b)
	}
	if len(sw.got) != 0 || !hasProblem(w.record(t, "alpha"), "the failover record cannot be read") {
		t.Fatalf("decisions %+v, problems %v", sw.got, whats(w.record(t, "alpha").Problems))
	}
}

func TestADampedHandBackIsAProblem(t *testing.T) {
	w, _, b := standbyWorld(t)
	w.viewer.view.Standby = &StandbyFacts{Primary: primarySeat, Standby: standbySeat, Acting: standbySeat}
	w.presence(t, "online")
	saved := failover.Saved{
		State: failover.State{Primary: failover.Run{Presence: failover.Online, Count: 5}, Handbacks: failover.DamperHandbacks, Quiet: 3},
		Stamp: failover.Stamp{BootID: "boot-a", BootMS: b.ms, HomeserverSinceMS: w.clock.Now().Add(-time.Hour).UnixMilli()},
	}
	if err := failover.Save(w.failoverFile(), saved, -1); err != nil {
		t.Fatal(err)
	}
	w.tick1(t, b)
	if !hasProblem(w.record(t, "alpha"), "the coordinator hand-back is damped") {
		t.Fatalf("problems %v", whats(w.record(t, "alpha").Problems))
	}
}

func TestTheRunsAreKeptBetweenTicks(t *testing.T) {
	w, _, b := standbyWorld(t)
	w.presence(t, "offline")
	for range 3 {
		w.tick1(t, b)
	}
	saved, found, err := failover.Load(w.failoverFile())
	if err != nil || !found {
		t.Fatalf("Load: %v, %v", found, err)
	}
	want := failover.State{Primary: failover.Run{Presence: failover.NotOnline, Count: 3}, Standby: failover.Run{Presence: failover.Online, Count: 3}, Quiet: 4}
	if saved.State != want || saved.Stamp.BootID != "boot-a" || saved.Stamp.BootMS != b.ms {
		t.Fatalf("saved %+v, want state %+v at boot %d", saved, want, b.ms)
	}
}

func TestAViewThatFailedMakesNoDecision(t *testing.T) {
	w, sw, b := standbyWorld(t)
	w.presence(t, "offline")
	w.viewer.err = errors.New("the view child failed")
	for range failover.AbsentAfter + 2 {
		w.tick1(t, b)
	}
	if len(sw.got) != 0 {
		t.Fatalf("a switch with no view: %+v", sw.got)
	}
}

// A switch the roster records and the view reports is finished by the next tick, whatever the
// presence says: the seam is given the finish, with the recorded seats.
func TestARecordedSwitchIsFinishedWhateverThePresenceSays(t *testing.T) {
	w, sw, b := standbyWorld(t)
	rec := failover.Switch{Demote: primarySeat, Promote: standbySeat}
	w.viewer.view.Standby = &StandbyFacts{Primary: primarySeat, Standby: standbySeat, Acting: primarySeat, Pending: rec}
	w.tick1(t, b)
	want := failover.Decision{Kind: failover.KindFinish, Switch: rec}
	if len(sw.got) != 1 || sw.got[0] != want {
		t.Fatalf("decisions %+v, want one: %+v", sw.got, want)
	}
}

// A resting team (Plan 00002 Task 0.3, DESIGN.md OQ5) gets no switch, however long the primary is
// absent, and keeps the runs as they were; when the rest ends the readings start again, so the
// takeover comes a full ten readings after, not at once.
func TestARestingTeamMakesNoSwitchAndTheReadingsStartAgainAfterIt(t *testing.T) {
	w, sw, b := standbyWorld(t)
	w.viewer.view.Standby.Resting = true
	w.presence(t, "offline")
	for range failover.AbsentAfter + 5 {
		w.tick1(t, b)
	}
	if len(sw.got) != 0 {
		t.Fatalf("a switch for a resting team: %+v", sw.got)
	}
	w.keptAsPrimed(t, "while the team rests")
	w.viewer.view.Standby.Resting = false
	// The first tick after the rest finds the runs broken by the gap and starts none, as the
	// priming tick does; the ten readings follow it.
	for i := 1; i <= failover.AbsentAfter; i++ {
		w.tick1(t, b)
		if len(sw.got) != 0 {
			t.Fatalf("a switch %d ticks after the rest ended: %+v", i, sw.got)
		}
	}
	w.tick1(t, b)
	if len(sw.got) != 1 || sw.got[0].Kind != failover.KindSwitch {
		t.Fatalf("decisions %+v, want the takeover once ten readings have been taken", sw.got)
	}
}

// A switch the roster records is half made, so a resting team still finishes it.
func TestARestingTeamStillFinishesARecordedSwitch(t *testing.T) {
	w, sw, b := standbyWorld(t)
	rec := failover.Switch{Demote: primarySeat, Promote: standbySeat}
	w.viewer.view.Standby = &StandbyFacts{Primary: primarySeat, Standby: standbySeat, Acting: primarySeat, Pending: rec, Resting: true}
	w.tick1(t, b)
	want := failover.Decision{Kind: failover.KindFinish, Switch: rec}
	if len(sw.got) != 1 || sw.got[0] != want {
		t.Fatalf("decisions %+v, want one: %+v", sw.got, want)
	}
}

// The step asks its guard under the held lock before it acts: a carry, a drill import or a restore
// the guard names makes no switch and keeps the runs, and a guard that cannot judge is the same.
func TestAGuardThatRefusesMakesNoSwitch(t *testing.T) {
	for name, refusal := range map[string]error{
		"a refusal":                errors.New("a carry is recorded"),
		"a guard that cannot tell": errors.New("cannot tell whether a carry is under way"),
	} {
		t.Run(name, func(t *testing.T) {
			w, sw, b := standbyWorld(t)
			w.guard = func(paths.TeamID) error { return refusal }
			w.presence(t, "offline")
			for range failover.AbsentAfter + 2 {
				w.tick1(t, b)
			}
			if len(sw.got) != 0 {
				t.Fatalf("a switch past a guard: %+v", sw.got)
			}
			w.keptAsPrimed(t, "behind a guard")
		})
	}
}

// Issue 175 (A and B of the Task 4.1 repeat review): a problem names its cause as a fixed class and
// never carries an error's own text, so the cause goes to the tick's diagnostic sink, by name, and
// the problem says where to look. The guard's problem says both of its causes: a record is held, or
// the guard could not tell.

// diagFor is the cause the tick gave its sink for the failover problem what, and whether it gave one.
func (w *world) diagFor(what string) (error, bool) {
	for _, d := range w.diags {
		if d.what == what {
			return d.err, true
		}
	}
	return nil, false
}

func TestAFailedSwitchSaysItsCauseOnTheDiagnosticSink(t *testing.T) {
	w, sw, b := standbyWorld(t)
	w.presence(t, "offline")
	cause := errors.New("the child could not write the roster")
	sw.err = cause
	for range failover.AbsentAfter {
		w.tick1(t, b)
	}
	got, said := w.diagFor("the coordinator switch could not be made")
	if !said || !errors.Is(got, cause) {
		t.Fatalf("the sink got %v (said %v), want the cause %v", got, said, cause)
	}
	for _, p := range w.record(t, "alpha").Problems {
		if p.What == "the coordinator switch could not be made" && strings.Contains(p.Fix, "health tick's log") {
			t.Fatalf("the problem points at a log nothing writes: %q", p.Fix)
		}
	}
}

func TestACorruptRunsFileSaysItsCauseOnTheDiagnosticSink(t *testing.T) {
	w, _, b := standbyWorld(t)
	w.presence(t, "offline")
	if err := os.WriteFile(w.failoverFile(), []byte(`{"v":9}`), 0o600); err != nil {
		t.Fatal(err)
	}
	w.tick1(t, b)
	if got, said := w.diagFor("the failover record cannot be read"); !said || got == nil {
		t.Fatalf("the sink got %v (said %v), want the decode error", got, said)
	}
}

func TestAGuardSaysItsCauseAndItsProblemNamesBothCauses(t *testing.T) {
	w, sw, b := standbyWorld(t)
	cause := errors.New("cannot tell whether a carry is under way")
	w.guard = func(paths.TeamID) error { return cause }
	w.presence(t, "offline")
	w.tick1(t, b)
	const held = "the coordinator switch is held while a restore, a carry or a drill import is recorded, or the guard could not tell whether one is"
	got, said := w.diagFor(held)
	if !said || !errors.Is(got, cause) || len(sw.got) != 0 {
		t.Fatalf("the sink got %v (said %v), decisions %+v; problems %v", got, said, sw.got, whats(w.record(t, "alpha").Problems))
	}
	if !hasProblem(w.record(t, "alpha"), held) {
		t.Fatalf("problems %v, want %q", whats(w.record(t, "alpha").Problems), held)
	}
}

// A sink that cannot be written to is a problem of its own, never a cause lost without a word.
func TestADiagnosticOutputThatCannotBeWrittenIsAProblem(t *testing.T) {
	w, _, b := standbyWorld(t)
	w.presence(t, "offline")
	w.guard = func(paths.TeamID) error { return errors.New("cannot tell") }
	w.diagErr = errors.New("write /dev/stderr: broken pipe")
	w.tick1(t, b)
	const lost = "the tick's diagnostic output cannot be written, so the cause of a failover step is lost"
	if !hasProblem(w.record(t, "alpha"), lost) {
		t.Fatalf("problems %v, want %q", whats(w.record(t, "alpha").Problems), lost)
	}
}

// A seam given without the sink the causes go to is refused: a failed step with nowhere to say why
// is the false pointer this replaces.
func TestADiagnosticSinkIsGivenWithTheSeam(t *testing.T) {
	cfg := Config{
		Failover: &switcher{}, Boot: (&boot{}).read, Period: time.Minute,
		FailoverPath: func(paths.TeamID) string { return "" }, FailoverGuard: func(paths.TeamID) error { return nil },
	}
	if _, err := cfg.failoverConfigured(); err == nil {
		t.Fatal("a seam with no diagnostic sink was accepted")
	}
	cfg.Diag = func(paths.TeamID, string, error) error { return nil }
	if on, err := cfg.failoverConfigured(); err != nil || !on {
		t.Fatalf("a seam with its sink: on %v, err %v", on, err)
	}
}

// A guard given without the seam is a configuration error, as the seam's own parts are.
func TestAGuardIsGivenWithTheSeam(t *testing.T) {
	cfg := Config{FailoverGuard: func(paths.TeamID) error { return nil }}
	if _, err := cfg.failoverConfigured(); err == nil {
		t.Fatal("a guard alone was accepted")
	}
}

// Plan 00002 Task 1.12a: the recorded returning marker is a fact the decision reads. With a stand-in
// acting and the primary present for PresentAfter readings, the marker is set, and the hand-back is
// decided only once the marker is recorded and the primary has been present HandBackAfter readings.
func TestThePrimaryBackSetsTheMarkerAndTheMarkedWaitEndsInTheHandBack(t *testing.T) {
	w, sw, b := standbyWorld(t)
	w.viewer.view.Standby = &StandbyFacts{Primary: primarySeat, Standby: standbySeat, Acting: standbySeat}
	w.presence(t, "online")
	for i := 1; i < failover.PresentAfter; i++ {
		w.tick1(t, b)
		if len(sw.got) != 0 {
			t.Fatalf("decisions %+v after %d readings, want none yet", sw.got, i)
		}
	}
	w.tick1(t, b)
	if len(sw.got) != 1 || sw.got[0].Kind != failover.KindSetReturning {
		t.Fatalf("decisions %+v, want the marker set once", sw.got)
	}
	// The roster now records it: the next readings are the wait.
	w.viewer.view.Standby = &StandbyFacts{Primary: primarySeat, Standby: standbySeat, Acting: standbySeat, Returning: true}
	for i := failover.PresentAfter + 1; i <= failover.HandBackAfter; i++ {
		w.tick1(t, b)
	}
	last := sw.got[len(sw.got)-1]
	if last.Kind != failover.KindSwitch || last.Reason != failover.ReasonPrimaryBack || last.Switch.Promote != primarySeat {
		t.Fatalf("decisions %+v, want the hand-back to the primary at the end", sw.got)
	}
}
