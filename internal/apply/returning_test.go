package apply

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/declare"
)

// Plan 00002 Task 1.12a: the roster's returning marker, which says the primary is back and a
// stand-in acting for it is to hand back after the wait. Only the run that RunReturning starts sets
// or withdraws it, and the hand-back that ends the stand-in's time clears it.

// presenceAdmin answers every presence read as one fixed reading, and records whose it was asked
// for, so a test can say what the primary's presence is without a sync from the seat.
type presenceAdmin struct {
	Admin
	state string
	found bool
	fail  error
	asked []string
}

func (p *presenceAdmin) Presence(_ context.Context, userID string) (string, bool, error) {
	p.asked = append(p.asked, userID)
	return p.state, p.found, p.fail
}

func runReturning(t *testing.T, w *world, team declare.Team, on bool) error {
	t.Helper()
	return runReturningSeeing(t, w, team, on, &presenceAdmin{Admin: w.admin, state: "online", found: true})
}

func runReturningSeeing(t *testing.T, w *world, team declare.Team, on bool, a *presenceAdmin) error {
	t.Helper()
	_, err := RunReturning(t.Context(), w.memberDeps(a), team, on)
	return err
}

// Plan 00002 Task 4.8: the child verb checks the primary is back before it sets the marker, so a
// reading the tick took a moment ago is not the only evidence; a seat that is not online, or whose
// presence cannot be read, leaves the marker unset and writes nothing.
func TestRunReturningSetsTheMarkerOnlyWhileThePrimaryIsOnline(t *testing.T) {
	for _, tc := range []struct {
		name  string
		state string
		found bool
	}{
		{"idle", "unavailable", true},
		{"offline", "offline", true},
		{"never seen", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, team := switchWorld(t)
			if _, err := runSwitch(t, w, team, Switch{Demote: coord, Promote: other}); err != nil {
				t.Fatal(err)
			}
			before, mark := w.file(t).roster, w.mark()
			a := &presenceAdmin{Admin: w.admin, state: tc.state, found: tc.found}
			err := runReturningSeeing(t, w, team, true, a)
			if err == nil || !strings.Contains(err.Error(), "not online") {
				t.Fatalf("err %v, want a refusal that the primary is not online", err)
			}
			if got := w.file(t).roster; got.Returning || got.Rev != before.Rev {
				t.Fatalf("roster changed: %+v", got)
			}
			if wrote := w.writes(mark); len(wrote) != 0 {
				t.Fatalf("wrote %v", wrote)
			}
			if want := []string{user(coord)}; !slices.Equal(a.asked, want) {
				t.Fatalf("asked about %v, want the declared primary %v", a.asked, want)
			}
		})
	}
}

func TestRunReturningLeavesTheMarkerUnsetWhenThePresenceCannotBeRead(t *testing.T) {
	w, team := switchWorld(t)
	if _, err := runSwitch(t, w, team, Switch{Demote: coord, Promote: other}); err != nil {
		t.Fatal(err)
	}
	before, mark := w.file(t).roster, w.mark()
	cause := errors.New("the homeserver did not answer")
	a := &presenceAdmin{Admin: w.admin, state: "online", found: true, fail: cause}
	err := runReturningSeeing(t, w, team, true, a)
	if !errors.Is(err, cause) || !strings.Contains(err.Error(), coord) {
		t.Fatalf("err %v, want the failed read returned by name and naming the primary", err)
	}
	var ae *Error
	if errors.As(err, &ae) && ae.Drift {
		t.Fatalf("err %v: a failed read is a failure the tick tries again, not a refusal (Drift)", err)
	}
	if got := w.file(t).roster; got.Returning || got.Rev != before.Rev {
		t.Fatalf("roster changed: %+v", got)
	}
	if wrote := w.writes(mark); len(wrote) != 0 {
		t.Fatalf("wrote %v", wrote)
	}
}

func TestRunReturningWithdrawsTheMarkerWhateverTheReading(t *testing.T) {
	w, team := switchWorld(t)
	if _, err := runSwitch(t, w, team, Switch{Demote: coord, Promote: other}); err != nil {
		t.Fatal(err)
	}
	if err := runReturning(t, w, team, true); err != nil {
		t.Fatal(err)
	}
	a := &presenceAdmin{Admin: w.admin, state: "offline", found: true}
	if err := runReturningSeeing(t, w, team, false, a); err != nil {
		t.Fatalf("withdraw with the primary gone again: %v", err)
	}
	if w.file(t).roster.Returning || len(a.asked) != 0 {
		t.Fatalf("returning %v, asked %v: a withdrawal reads no presence", w.file(t).roster.Returning, a.asked)
	}
}

func TestRunReturningSetsAndWithdrawsTheMarkerWhileAStandInActs(t *testing.T) {
	w, team := switchWorld(t)
	if _, err := runSwitch(t, w, team, Switch{Demote: coord, Promote: other}); err != nil {
		t.Fatal(err)
	}
	if err := runReturning(t, w, team, true); err != nil {
		t.Fatalf("set: %v", err)
	}
	f := w.file(t).roster
	if !f.Returning || f.Pending != nil {
		t.Fatalf("returning %v, pending %+v, want it set and none pending", f.Returning, f.Pending)
	}
	got, err := DeriveRoster(f, team, true)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Failover.Returning {
		t.Fatalf("the derived roster does not carry the marker: %+v", got.Failover)
	}
	if err := runReturning(t, w, team, false); err != nil {
		t.Fatalf("withdraw: %v", err)
	}
	if w.file(t).roster.Returning {
		t.Fatal("the marker is still set after the withdrawal")
	}
	if err := runReturning(t, w, team, false); err != nil {
		t.Fatalf("a withdrawal with no marker set is no failure: %v", err)
	}
}

func TestRunReturningRefusesWhileThePrimaryActsAndWritesNothing(t *testing.T) {
	w, team := switchWorld(t)
	before, mark := w.file(t).roster, w.mark()
	err := runReturning(t, w, team, true)
	if err == nil || !strings.Contains(err.Error(), "stand-in") {
		t.Fatalf("err %v, want a refusal naming that no stand-in acts", err)
	}
	if got := w.file(t).roster; got.Returning || got.Rev != before.Rev {
		t.Fatalf("roster changed: %+v", got)
	}
	if wrote := w.writes(mark); len(wrote) != 0 {
		t.Fatalf("wrote %v", wrote)
	}
}

func TestTheHandBackClearsTheMarker(t *testing.T) {
	w, team := switchWorld(t)
	if _, err := runSwitch(t, w, team, Switch{Demote: coord, Promote: other}); err != nil {
		t.Fatal(err)
	}
	if err := runReturning(t, w, team, true); err != nil {
		t.Fatal(err)
	}
	if _, err := runSwitch(t, w, team, Switch{Demote: other, Promote: coord}); err != nil {
		t.Fatal(err)
	}
	if f := w.file(t).roster; f.Coordinator != coord || f.Returning {
		t.Fatalf("acting %q, returning %v, want the primary and no marker", f.Coordinator, f.Returning)
	}
}

func TestTheMarkerIsKeptInTheRosterFileOnlyWhenSet(t *testing.T) {
	w, team := switchWorld(t)
	if strings.Contains(string(w.file(t).roster.Encode()), "returning") {
		t.Fatal("an unset marker is written")
	}
	if _, err := runSwitch(t, w, team, Switch{Demote: coord, Promote: other}); err != nil {
		t.Fatal(err)
	}
	if err := runReturning(t, w, team, true); err != nil {
		t.Fatal(err)
	}
	f := w.file(t).roster
	back, err := DecodeRosterFile(f.Encode(), f.Team)
	if err != nil || !back.Returning {
		t.Fatalf("round trip: %v, returning %v", err, back.Returning)
	}
	bad := strings.Replace(string(f.Encode()), `"returning":true`, `"returning":false`, 1)
	if _, err := DecodeRosterFile([]byte(bad), f.Team); err == nil {
		t.Fatal("accepted a marker written false")
	}
}
