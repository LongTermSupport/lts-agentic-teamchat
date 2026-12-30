package deliver_test

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/deliver"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// Plan 00002 Task 1.8b: when the seat is now a worker, a `role` bounce among its receipts says
// it is no longer the coordinator; no other row of the same delivery says it.
func TestADemotedSeatsRoleBounceSaysItIsNoLongerTheCoordinator(t *testing.T) {
	rows := []state.Sent{
		sentRow('s', onTeam("myrepo.2+desk.podman"), proto.ReceiptBounced, proto.ReasonRole, sentMS+10),
		sentRow('t', onTeam("myrepo.2+desk.podman"), proto.ReceiptBounced, proto.ReasonStale, sentMS+11),
	}
	b := build(t, []deliver.Item{peer('e', sentMS, "pushed")}, deliver.Facts{Receipts: rows, Demoted: true})
	if !strings.Contains(b.Text, "\nreceipt: '"+id('s')+"' to myrepo.2+desk.podman: bounced (role, you are no longer the coordinator)") ||
		!strings.Contains(b.Text, "\nreceipt: '"+id('t')+"' to myrepo.2+desk.podman: bounced (stale)") {
		t.Fatalf("receipts in\n%s", b.Text)
	}
	b = build(t, []deliver.Item{peer('e', sentMS, "pushed")}, deliver.Facts{Receipts: rows})
	if strings.Contains(b.Text, "no longer the coordinator") {
		t.Fatalf("a seat still the coordinator was told it is not:\n%s", b.Text)
	}
}
