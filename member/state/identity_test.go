package state

import (
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/homefs"
)

// The member's seat ID is read from its store, for a reader that is not the member: the handle of
// the store's user, and nothing for a seat directory with no store yet.
func TestStoreHandleReadsTheMembersSeatID(t *testing.T) {
	w := newWorld(t)
	seatRoot, err := homefs.Open(w.seat.Dir(), homefs.Private)
	check(t, err)
	t.Cleanup(func() { check(t, seatRoot.Close()) })
	got, err := StoreHandle(seatRoot, w.seat)
	check(t, err)
	if got != "" {
		t.Fatalf("a seat with no store has the seat ID %q", got)
	}
	l := heldSeat(t, w)
	sw := newWriter(t, w, l)
	s := sampleStore(t)
	check(t, sw.Write(s))
	got, err = StoreHandle(seatRoot, w.seat)
	check(t, err)
	if want := "repo.2+site.podman"; got != want {
		t.Fatalf("StoreHandle = %q, want %q (user %s)", got, want, s.UserID)
	}
}

func TestStoreHandleRefusesAStoreThatDoesNotRead(t *testing.T) {
	w := newWorld(t)
	seatRoot, err := homefs.Open(w.seat.Dir(), homefs.Private)
	check(t, err)
	t.Cleanup(func() { check(t, seatRoot.Close()) })
	check(t, seatRoot.Replace(w.seat.Store(), []byte("{}"), 0o600))
	if _, err := StoreHandle(seatRoot, w.seat); err == nil {
		t.Fatal("a store that is not one read as a seat ID")
	}
}
