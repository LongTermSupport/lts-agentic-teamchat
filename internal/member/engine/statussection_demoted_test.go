package engine

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/team"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// Plan 00002 Task 1.8b: a seat that is now a worker and whose send bounced `role` reads, on that
// receipt's line, that it is no longer the coordinator; a seat that still coordinates is not told.
func TestARoleBounceToAWorkerSaysItIsNoLongerTheCoordinator(t *testing.T) {
	for _, c := range []struct {
		role string
		told bool
	}{{proto.RoleWorker, true}, {proto.RoleCoordinator, false}} {
		t.Run(c.role, func(t *testing.T) {
			pw := newProofWorld(t)
			a := tid(t, "alpha")
			pw.live(a)
			pw.e.SetHealth(a, team.Health{Role: c.role, Verified: true})
			pw.heardSend(a, 50, proto.ReceiptBounced, proto.ReasonRole)
			text := pw.deliver(a, false, peerItem(a, 1, startWall, "status"))
			line := "\nreceipt: '" + evID(50) + "' to " + handleOf(t, a, 2) + ": bounced (role"
			if !strings.Contains(text, line) {
				t.Fatalf("the delivery carries no role receipt:\n%s", text)
			}
			if got := strings.Contains(text, line+", you are no longer the coordinator)"); got != c.told {
				t.Fatalf("told = %t, want %t:\n%s", got, c.told, text)
			}
		})
	}
}
