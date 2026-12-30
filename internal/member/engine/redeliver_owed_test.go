package engine

import (
	"slices"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/faketranscript"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/wire"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// Plan 00267 Task 5.2, two cases of the branch whose fix is on main (redeliveredItem keeps what a
// delivery through sync keeps): a drop redelivered while its bounce is still owed, and a
// redelivered item's proof.

// The item is back in pending and off the ledger, and the receipt already owed for its bounce is
// still owed: the redelivery does not withdraw it (its delivery's receipt supersedes it later).
func TestRedeliverOfADropWhoseBounceIsOwed(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops, f := w.droppedTeam(proto.ReasonRate)
	f.setVerdict(evID(3), peerVerdict(ops))
	owed := owedLine(3, agent(ops, 2), proto.ReceiptBounced, proto.ReasonRate)
	before := w.store(ops)
	checkOwed(t, before, owed)
	if !slices.ContainsFunc(before.Dropped, func(d state.Dropped) bool { return d.ID == evID(3) }) {
		t.Fatalf("before: the ledger holds %+v", before.Dropped)
	}
	id := evID(3)
	if a := w.dropped(wire.DroppedArgs{Redeliver: &id}); a.d.Error != nil {
		t.Fatalf("redeliver of an owed drop = %v", a.d.Error)
	}
	after := w.store(ops)
	if slices.ContainsFunc(after.Dropped, func(d state.Dropped) bool { return d.ID == id }) ||
		len(after.Pending) != 1 || after.Pending[0].ID != id {
		t.Fatalf("after: dropped %+v, pending %+v", after.Dropped, after.Pending)
	}
	checkOwed(t, after, owed)
}

// A redelivered item (a late one) proven delivered owes its sender the delivered receipt, as any
// agent item's proof does.
func TestARedeliveredItemsProofOwesItsDeliveredReceipt(t *testing.T) {
	pw := newProofWorld(t)
	a := tid(t, "alpha")
	pw.live(a)
	it := peerItem(a, 3, startWall, "again")
	it.Pending.Late = true
	text := pw.deliver(a, true, it)
	checkOwed(t, pw.store(a), owedLine(3, agent(a, 2), proto.ReceiptHeld, proto.ReasonAbsent))
	pw.tr.Record(text, faketranscript.Idle, 0)
	pw.settled(a)
	checkOwed(t, pw.store(a), owedLine(3, agent(a, 2), proto.ReceiptDelivered, ""))
}
