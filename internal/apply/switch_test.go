package apply

import (
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/declare"
)

// Plan 00002 Task 1.5a: the writer of the coordinator switch the health tick decides. It records the
// switch in the roster's pending record before it writes any part of it, then makes it through the
// one function that assigns the acting seat; a refusal writes nothing.

// switchWorld is a team applied with a standby declared, coord acting, both seats members.
func switchWorld(t *testing.T) (*world, declare.Team) {
	t.Helper()
	w := newWorld(t)
	w.applied(t, teamDoc())
	w.addMember(t, coord, enrolled())
	w.addMember(t, other, enrolled())
	res := w.applied(t, standbyDoc())
	team, err := declare.DecodeTeamFile(res.TeamFile)
	if err != nil {
		t.Fatal(err)
	}
	return w, team
}

func runSwitch(t *testing.T, w *world, team declare.Team, sw Switch) (Result, error) {
	t.Helper()
	return RunSwitch(t.Context(), w.memberDeps(nil), team, sw)
}

func TestRunSwitchMakesTheSwitch(t *testing.T) {
	w, team := switchWorld(t)
	res, err := runSwitch(t, w, team, Switch{Demote: coord, Promote: other})
	if err != nil {
		t.Fatalf("RunSwitch: %v", err)
	}
	if !slices.Equal(res.Roles, []RoleChange{{coord, RoleDemoted}, {other, RolePromoted}}) {
		t.Fatalf("roles %v", res.Roles)
	}
	if got := w.file(t).roster; got.Coordinator != other || got.Pending != nil {
		t.Fatalf("acting %q, pending %+v, want %q and none", got.Coordinator, got.Pending, other)
	}
}

func TestRunSwitchHandsBackToThePrimary(t *testing.T) {
	w, team := switchWorld(t)
	if _, err := runSwitch(t, w, team, Switch{Demote: coord, Promote: other}); err != nil {
		t.Fatal(err)
	}
	res, err := runSwitch(t, w, team, Switch{Demote: other, Promote: coord})
	if err != nil {
		t.Fatalf("RunSwitch: %v", err)
	}
	if !slices.Equal(res.Roles, []RoleChange{{other, RoleDemoted}, {coord, RolePromoted}}) {
		t.Fatalf("roles %v", res.Roles)
	}
	if got := w.file(t).roster.Coordinator; got != coord {
		t.Fatalf("acting %q, want %q", got, coord)
	}
}

// A switch the declaration does not allow, or one decided from an acting seat that is no longer
// the acting seat, is refused with nothing written, and the next tick decides again.
func TestRunSwitchRefusesWhatItCannotMakeAndWritesNothing(t *testing.T) {
	third := "myrepo.9+desk.podman"
	cases := map[string]Switch{
		"a target the declaration does not name": {Demote: coord, Promote: third},
		"a demote that is not the acting seat":   {Demote: other, Promote: coord},
		"a target that is the acting seat":       {Demote: coord, Promote: coord},
		"no target":                              {Demote: coord},
	}
	for name, sw := range cases {
		t.Run(name, func(t *testing.T) {
			w, team := switchWorld(t)
			before, mark := w.file(t).roster, w.mark()
			if _, err := runSwitch(t, w, team, sw); err == nil {
				t.Fatal("accepted")
			}
			if got := w.file(t).roster; got.Coordinator != before.Coordinator || got.Pending != nil || got.Rev != before.Rev {
				t.Fatalf("roster changed: %+v", got)
			}
			if wrote := w.writes(mark); len(wrote) != 0 {
				t.Fatalf("wrote %v", wrote)
			}
		})
	}
}

// The switch is recorded before any write: with the roster unwritable, nothing else is.
func TestRunSwitchRecordsBeforeAnyWrite(t *testing.T) {
	w, team := switchWorld(t)
	repair, mark := w.breakRoster(t), w.mark()
	if _, err := runSwitch(t, w, team, Switch{Demote: coord, Promote: other}); err == nil {
		t.Fatal("a roster that cannot be written is not a failure")
	}
	if wrote := w.writes(mark); len(wrote) != 0 {
		t.Fatalf("wrote %v before the record", wrote)
	}
	repair()
	if got := w.file(t).roster; got.Coordinator != coord || got.Pending != nil {
		t.Fatalf("acting %q, pending %+v after the failure", got.Coordinator, got.Pending)
	}
}

// A recorded switch whose target the decision has since found ineligible is finished to the seat the
// decision now names: the record is pointed at it, and the old target is never promoted.
func TestRunSwitchPointsARecordedSwitchAtTheTargetItNowNames(t *testing.T) {
	w, team := switchWorld(t)
	s := w.file(t)
	s.roster.Coordinator = ""
	s.roster.Pending = &Pending{Op: OpFailoverSwitch, Step: StepRole + " " + RoleDemoted + " " + coord, SinceMS: 5, Switch: &Switch{Demote: coord, Promote: other}}
	if err := s.saveRoster(); err != nil {
		t.Fatal(err)
	}
	res, err := runSwitch(t, w, team, Switch{Promote: coord})
	if err != nil {
		t.Fatalf("RunSwitch: %v", err)
	}
	if got := w.file(t).roster; got.Coordinator != coord || got.Pending != nil {
		t.Fatalf("acting %q, pending %+v, want %q and none", got.Coordinator, got.Pending, coord)
	}
	if slices.Contains(res.Roles, RoleChange{other, RolePromoted}) {
		t.Fatalf("roles %v promote the old target", res.Roles)
	}
}

// Plan 00002 Task 4.3: a recorded switch is finished only to a seat a new switch would be allowed to
// promote. A standby parked after the switch was recorded is not promoted by the run that finishes it.
func TestARecordedSwitchIsNotMadeToASeatParkedSinceItWasRecorded(t *testing.T) {
	w, team := switchWorld(t)
	s := w.file(t)
	s.roster.Pending = &Pending{Op: OpFailoverSwitch, Step: StepRecord, SinceMS: 5, Switch: &Switch{Demote: coord, Promote: other}}
	m := s.roster.Members[other]
	m.State = MemberParked
	s.roster.Members[other] = m
	if err := s.saveRoster(); err != nil {
		t.Fatal(err)
	}
	res, err := runSwitch(t, w, team, Switch{Demote: coord, Promote: other})
	if err != nil {
		t.Fatalf("RunSwitch: %v", err)
	}
	if got := w.file(t).roster; got.Coordinator == other || got.Pending != nil {
		t.Fatalf("acting %q, pending %+v: the parked seat was promoted or the record was kept", got.Coordinator, got.Pending)
	}
	// The run succeeds and leaves the declared coordinator acting, which may be the very seat that
	// was absent: the Note is the only trace of that run, and the next tick reports the team as
	// uncovered if the seat is still absent (issue 175, D).
	if got := w.file(t).roster.Coordinator; got != coord {
		t.Fatalf("acting %q after the switch was not made, want the declared coordinator %q", got, coord)
	}
	if slices.Contains(res.Roles, RoleChange{other, RolePromoted}) {
		t.Fatalf("roles %v promote the parked seat", res.Roles)
	}
	if !slices.ContainsFunc(res.Notes, func(n string) bool { return strings.Contains(n, "was not made") }) {
		t.Fatalf("notes %q say nothing of the switch not made", res.Notes)
	}
}

// A run asked again for a switch already recorded finishes that record and makes no second one.
func TestRunSwitchAgainFinishesTheRecordedSwitch(t *testing.T) {
	w, team := switchWorld(t)
	s := w.file(t)
	s.roster.Pending = &Pending{Op: OpFailoverSwitch, Step: StepRecord, SinceMS: 5, Switch: &Switch{Demote: coord, Promote: other}}
	if err := s.saveRoster(); err != nil {
		t.Fatal(err)
	}
	res, err := runSwitch(t, w, team, Switch{Demote: coord, Promote: other})
	if err != nil {
		t.Fatalf("RunSwitch: %v", err)
	}
	if got := w.file(t).roster; got.Coordinator != other || got.Pending != nil || len(res.Roles) != 2 {
		t.Fatalf("acting %q, pending %+v, roles %v", got.Coordinator, got.Pending, res.Roles)
	}
}
