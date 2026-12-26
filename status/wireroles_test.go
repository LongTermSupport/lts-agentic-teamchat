package status

import (
	"slices"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/duty"
	wire "github.com/LongTermSupport/lts-agentic-teamchat/internal/roles"
)

// A record member's role is the wire role of its seat (roles.ForDuty): the coordinator's, the
// liaison's or a worker's, never the roster's own role (reviewer, collaborator, deployer or
// suspended). Every role the one writer of that projection can return must be one the record
// accepts, or a roster of that shape would make the tick's record unwritable; the check is over the
// projection's whole domain, so a role it learns to return is caught here before it is written.
func TestEveryWireRoleOfASeatIsOneTheRecordAccepts(t *testing.T) {
	for _, d := range duty.All {
		for _, coordinator := range []bool{true, false} {
			got := wire.ForDuty(coordinator, d)
			if !slices.Contains(roles, got) {
				t.Errorf("roles.ForDuty(%v, %q) = %q, which the record refuses (accepts %v)", coordinator, d, got, roles)
			}
		}
	}
}
