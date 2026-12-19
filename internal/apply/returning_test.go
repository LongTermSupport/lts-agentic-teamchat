package apply

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/declare"
)

// Plan 00002 Task 1.12a: the roster's returning marker, which says the primary is back and a
// stand-in acting for it is to hand back after the wait. Only the run that RunReturning starts sets
// or withdraws it, and the hand-back that ends the stand-in's time clears it.

func runReturning(t *testing.T, w *world, team declare.Team, on bool) error {
	t.Helper()
	_, err := RunReturning(t.Context(), w.memberDeps(nil), team, on)
	return err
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
