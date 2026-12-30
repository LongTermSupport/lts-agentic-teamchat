package view

import (
	"net/http"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/apply"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/failover"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/health"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/matrix/fakehs"
	"github.com/LongTermSupport/lts-agentic-teamchat/matrix"
)

// Plan 00002 Task 1.5: with a standby declared, the view gives the presence state of the declared
// coordinator and of the standby, which the health tick judges absence and presence from. A seat the
// homeserver has no presence for is left out (unknown); a read the homeserver fails is the view's
// error, as every other read of it is, so a tick that cannot read presence makes no switch.

func withStandby(doc map[string]any) {
	team, ok := doc["team"].(map[string]any)
	if !ok {
		panic("fixture: no team")
	}
	team["standbys"] = []any{worker}
}

func (w *world) syncs(t *testing.T, handle string) {
	t.Helper()
	if _, err := w.seat(t, handle).Sync(t.Context(), matrix.SyncRequest{}); err != nil {
		t.Fatalf("%s syncs: %v", handle, err)
	}
}

func TestThePresenceOfTheDeclaredSeatsIsRead(t *testing.T) {
	w := newWorldOf(t, nil, withStandby)
	if got := w.read(t).Presence; len(got) != 0 {
		t.Fatalf("seats never seen syncing have presence %v, want none (unknown)", got)
	}
	w.syncs(t, coord)
	w.syncs(t, worker)
	got := w.read(t).Presence
	if len(got) != 2 || got[coord] != "online" || got[worker] != "online" {
		t.Fatalf("presence %v, want both online", got)
	}
	if _, err := w.seat(t, coord).Sync(t.Context(), matrix.SyncRequest{SetPresence: "offline"}); err != nil {
		t.Fatal(err)
	}
	if got := w.read(t).Presence; got[coord] != "offline" || got[worker] != "online" {
		t.Fatalf("after the coordinator sets offline: %v", got)
	}
}

func TestNoPresenceIsReadWithoutAStandby(t *testing.T) {
	w := newWorld(t)
	w.syncs(t, coord)
	if got := w.read(t).Presence; got != nil {
		t.Fatalf("a team with no standby has presence %v, want none", got)
	}
}

func TestAPresenceThatCannotBeReadIsTheViewsError(t *testing.T) {
	w := newWorldOf(t, nil, withStandby)
	w.syncs(t, coord)
	w.srv.Inject(fakehs.Fault{Method: http.MethodGet, Path: "/presence/", Status: http.StatusInternalServerError, Body: []byte(`{"errcode":"M_UNKNOWN","error":"x"}`)})
	if _, err := Read(t.Context(), w.admin, w.input(t)); err == nil {
		t.Fatal("a presence the homeserver failed to answer was read")
	}
}

// The facts the switch decision reads from the declaration and the roster: the declared pair, the
// seat that acts, and whether either seat is gone (not an enrolled member).
func TestTheStandbyFactsAreTheDeclarationAndTheRoster(t *testing.T) {
	w := newWorldOf(t, nil, withStandby)
	want := &health.StandbyFacts{Primary: coord, Standby: worker, Acting: coord}
	if got := w.read(t).Standby; got == nil || *got != *want {
		t.Fatalf("standby facts %+v, want %+v", got, want)
	}
	w.editRoster(t, func(f *apply.RosterFile) {
		m := f.Members[worker]
		m.State = apply.MemberParked
		f.Members[worker] = m
		f.Coordinator = worker
	})
	want = &health.StandbyFacts{Primary: coord, Standby: worker, Acting: worker, StandbyGone: true}
	if got := w.read(t).Standby; got == nil || *got != *want {
		t.Fatalf("with the standby parked and acting: %+v, want %+v", got, want)
	}
}

func TestNoStandbyFactsWithoutAStandby(t *testing.T) {
	if got := newWorld(t).read(t).Standby; got != nil {
		t.Fatalf("a team with no standby has facts %+v", got)
	}
}

// A switch recorded in the roster and not finished is in the standby facts, so the decision finishes it
// whatever the reading says; a pending operation of another op is not.
func TestARecordedSwitchIsInTheStandbyFacts(t *testing.T) {
	w := newWorldOf(t, nil, withStandby)
	w.editRoster(t, func(f *apply.RosterFile) {
		f.Pending = &apply.Pending{Op: apply.OpFailoverSwitch, Step: apply.StepRecord, SinceMS: 5, Switch: &apply.Switch{Demote: coord, Promote: worker}}
	})
	want := &health.StandbyFacts{Primary: coord, Standby: worker, Acting: coord, Pending: failover.Switch{Demote: coord, Promote: worker}}
	if got := w.read(t).Standby; got == nil || *got != *want {
		t.Fatalf("standby facts %+v, want %+v", got, want)
	}
	w.editRoster(t, func(f *apply.RosterFile) { f.Pending = &apply.Pending{Op: apply.OpTeamApply, Step: "rooms"} })
	if got := w.read(t).Standby; got == nil || got.Pending.Promote != "" {
		t.Fatalf("another operation's record is a switch: %+v", got)
	}
}
