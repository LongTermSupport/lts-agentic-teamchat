package proto

import (
	"strings"
	"testing"
)

// Plan 00002 Task 1.8b: a sender whose coordinator-only message was dropped for its role is told
// on that receipt's own line that it is no longer the coordinator, and on no other receipt.
func TestADemotedSenderIsToldOnTheRoleReceipt(t *testing.T) {
	row := ReceiptLine{ID: pingEvent, To: "myrepo.2+desk.podman", State: ReceiptBounced, Reason: ReasonRole, Demoted: true}
	line, ok := row.line()
	if !ok || !strings.HasSuffix(line, ": bounced (role, you are no longer the coordinator)") {
		t.Fatalf("line = %q, %v", line, ok)
	}
	row.Demoted = false
	line, ok = row.line()
	if !ok || !strings.HasSuffix(line, ": bounced (role)") {
		t.Fatalf("an undemoted sender's line = %q, %v", line, ok)
	}
	for _, other := range []ReceiptLine{
		{ID: pingEvent, To: "myrepo.2+desk.podman", State: ReceiptBounced, Reason: ReasonSender, Demoted: true},
		{ID: pingEvent, To: "myrepo.2+desk.podman", State: ReceiptDelivered, Demoted: true},
	} {
		if line, ok := other.line(); ok {
			t.Errorf("a demoted mark on %s/%s rendered %q", other.State, other.Reason, line)
		}
	}
}
