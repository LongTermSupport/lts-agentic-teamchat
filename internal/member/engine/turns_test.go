package engine

import (
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
)

// Plan 00008 Task 4.1 (D5): status counts the deliveries a team's session was woken by and the
// items they carried, since the link started, so turns per message can be read off it.
func TestStatusCountsDeliveriesAndTheirItems(t *testing.T) {
	dw := newDeliveryWorld(t, state.DeliverySocket)
	a := tid(t, "alpha")
	dw.live(a)
	dw.facts(false)
	dw.persist(a, humanItem(a, 1, startWall, "one"), humanItem(a, 2, startWall+1, "two"))
	dw.next()
	dw.settle()
	got := dw.statusTeamRecord().Counts
	if got.Deliveries != 1 || got.DeliveredItems != 2 {
		t.Fatalf("after one delivery of two items: deliveries %d, items %d, want 1 and 2", got.Deliveries, got.DeliveredItems)
	}
	dw.advance(paceWait)
	dw.persist(a, humanItem(a, 3, startWall+5, "three"))
	dw.next()
	dw.settle()
	got = dw.statusTeamRecord().Counts
	if got.Deliveries != 2 || got.DeliveredItems != 3 {
		t.Fatalf("after a second delivery of one item: deliveries %d, items %d, want 2 and 3", got.Deliveries, got.DeliveredItems)
	}
}
