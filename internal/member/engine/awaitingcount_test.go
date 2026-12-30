package engine

import (
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
)

// Issue 97: items written to the session's socket and awaiting the delivery's proof are not in
// pending, so pending 0 read as "nothing arrived" beside items written and never proven. Status
// counts them in awaiting, in status.json and in the team record, and pending is unchanged.
func TestStatusCountsItemsAwaitingProof(t *testing.T) {
	dw := newDeliveryWorld(t, state.DeliverySocket)
	a := tid(t, "alpha")
	dw.live(a)
	dw.persist(a, humanItem(a, 1, startWall, "hello"), humanItem(a, 2, startWall+1, "again"))
	dw.facts(true)
	dw.next()
	dw.until(func() bool { return len(dw.e.teams[a].store.Awaiting) == 1 })
	if got := len(dw.store(a).Awaiting[0].IDs); got != 2 {
		t.Fatalf("the awaiting entry holds %d items, want both written together", got)
	}
	row := dw.status().Teams[0]
	if row.Pending != 0 || row.Awaiting != 2 {
		t.Errorf("status.json: pending %d awaiting %d, want 0 and 2", row.Pending, row.Awaiting)
	}
	tr := dw.teamRecord(a)
	if tr.Pending != 0 || tr.Awaiting != 2 {
		t.Errorf("the team record: pending %d awaiting %d, want 0 and 2", tr.Pending, tr.Awaiting)
	}
}

// A team with nothing awaiting a proof says so: awaiting is 0, never a count of pending items.
func TestStatusAwaitingIsZeroWhenNothingAwaitsProof(t *testing.T) {
	dw := newDeliveryWorld(t, state.DeliverySocket)
	a := tid(t, "alpha")
	dw.live(a)
	dw.persist(a, humanItem(a, 1, startWall, "hello"))
	row := dw.status().Teams[0]
	if row.Pending != 1 || row.Awaiting != 0 {
		t.Errorf("status.json: pending %d awaiting %d, want 1 and 0 for an item not yet written", row.Pending, row.Awaiting)
	}
}
