package teamsync

import (
	"runtime"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/testwait"
)

// Issue 143: a receipt owed while the meta room is not joined is kept for the team's backoff, and
// the join that comes after it is the event it waits for. It is posted when the room is joined,
// not at the backoff after it, which on a loaded host is the 30 seconds a sender waits for its
// held receipt. The clock is never advanced here, so only the join can have posted it.
func TestAnOwedReceiptKeptForTheMetaRoomIsPostedWhenTheRoomIsJoined(t *testing.T) {
	w := newWorld(t)
	w.forbidJoinOf(w.ids.Meta, 1)
	rc := newFakeReceipts()
	tm := w.newTeam(withReceipts(rc))
	waits := make(chan time.Duration, 8)
	tm.onReceiptWait = func(d time.Duration) { waits <- d }
	r := w.startTeam(tm)
	w.batch()
	r.poll(t)
	id := w.say(alice, human("one", user(me)))
	rc.addOwed(bounceOf(id))
	select {
	case <-waits:
	case <-testwait.Done(t):
		t.Fatal("the receipt was not kept for the backoff")
	}
	if len(rc.leftOwed()) != 1 {
		t.Fatalf("before the join: owed %+v", rc.leftOwed())
	}
	next := w.roster
	next.Name = "Alpha again"
	w.writeRoster(next)
	r.poll(t)
	w.batch()
	waitMetaJoined(t, tm)
	if got := w.sentOwed(rc); got != bounceOf(id) {
		t.Fatalf("posted %+v", got)
	}
	if n := len(w.postedReceipts()); n != 1 {
		t.Fatalf("%d receipts in the meta room, want 1", n)
	}
}

// Issue 143: the kit announce kept for a meta room not yet joined is posted when the room is
// joined, with the clock still, not at its backoff.
func TestAnAnnounceKeptForTheMetaRoomIsPostedWhenTheRoomIsJoined(t *testing.T) {
	w := newWorld(t)
	w.forbidJoinOf(w.ids.Meta, 1)
	tm := w.newTeam(withReceipts(newFakeReceipts()))
	r := w.startTeam(tm)
	w.batch()
	r.poll(t)
	next := w.roster
	next.Name = "Alpha again"
	w.writeRoster(next)
	r.poll(t)
	waitMetaJoined(t, tm)
	for i := 0; i < announceWindow && w.announcePuts() < 1; i++ {
		runtime.Gosched()
	}
	if n := w.announcePuts(); n != 1 {
		t.Fatalf("%d announces posted once the room was joined, want 1", n)
	}
}
