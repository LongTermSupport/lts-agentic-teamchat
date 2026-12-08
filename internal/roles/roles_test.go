package roles_test

import (
	"slices"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/duty"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/modelladder"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/roles"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// contract is r's contract, which every role of the closed set has.
func contract(t *testing.T, r roles.Role) roles.Contract {
	t.Helper()
	c, ok := roles.ContractOf(r)
	if !ok || c.Role != r {
		t.Fatalf("role %q: contract %+v, found %v", r, c, ok)
	}
	return c
}

// Plan 00003 Task 1.2: the closed role set, each role with a contract held as data.
func TestEveryRoleHasAContract(t *testing.T) {
	want := []roles.Role{roles.Coordinator, roles.Worker, roles.Reviewer, roles.Collaborator, roles.Deployer}
	if !slices.Equal(roles.All, want) {
		t.Fatalf("the role set is %v, want %v", roles.All, want)
	}
	for _, r := range roles.All {
		contract(t, r)
		if back, ok := roles.Parse(string(r)); !ok || back != r {
			t.Errorf("role %q does not parse back: %q, %v", r, back, ok)
		}
	}
	if _, ok := roles.ContractOf("probe"); ok {
		t.Error("an unknown role has a contract")
	}
	if _, ok := roles.Parse("Worker"); ok {
		t.Error("a role is spelt exactly")
	}
}

// D3, D4: no role has a default floor but the deployer's; the deployer's absolute floor is sonnet at
// medium and its default is opus 5.5 at medium; no other role has an absolute floor.
func TestFloorsAreOnlyTheDeployers(t *testing.T) {
	for _, r := range roles.All {
		c := contract(t, r)
		def, hasDef := c.DefaultFloor()
		abs, hasAbs := c.AbsoluteFloor()
		if r != roles.Deployer {
			if hasDef || hasAbs {
				t.Errorf("role %q has a floor: default %+v, absolute %+v", r, def, abs)
			}
			continue
		}
		if !hasDef || !hasAbs {
			t.Fatalf("the deployer lacks a floor: default %v, absolute %v", hasDef, hasAbs)
		}
		if def.Family != modelladder.Opus || !def.Versioned || def.Major != 5 || def.Minor != 5 || def.Effort != modelladder.Medium {
			t.Errorf("the deployer's default floor is %+v, want opus 5.5 at medium", def)
		}
		if abs.Family != modelladder.Sonnet || abs.Versioned || abs.Effort != modelladder.Medium {
			t.Errorf("the deployer's absolute floor is %+v, want sonnet at medium", abs)
		}
		// The default is never below the absolute floor.
		if !modelladder.Meets(modelladder.Model{Family: def.Family, Major: def.Major, Minor: def.Minor}, def.Effort, abs) {
			t.Error("the deployer's default floor is below its absolute floor")
		}
	}
}

// D6: only the deployer needs a host session.
func TestOnlyTheDeployerNeedsAHost(t *testing.T) {
	for _, r := range roles.All {
		if c := contract(t, r); c.NeedsHost != (r == roles.Deployer) {
			t.Errorf("role %q: NeedsHost %v", r, c.NeedsHost)
		}
	}
}

// The roles on the wire today are the roster's, and a duty maps onto a role that is on the wire: one
// definition of each role, checked here against proto and duty.
func TestTheRolesAgreeWithTheWireAndTheDuties(t *testing.T) {
	var onWire []string
	for _, r := range roles.All {
		if contract(t, r).OnWire {
			onWire = append(onWire, string(r))
		}
	}
	if !slices.Equal(onWire, []string{proto.RoleCoordinator, proto.RoleWorker}) {
		t.Errorf("roles on the wire %v, want the roster's coordinator and worker", onWire)
	}
	for _, d := range duty.All {
		if r := roles.OfDuty(d); !contract(t, r).OnWire {
			t.Errorf("duty %q maps to %q, which is not a role on the wire", d, r)
		}
	}
	if roles.OfDuty(duty.Coordinator) != roles.Coordinator || roles.OfDuty(duty.Worker) != roles.Worker {
		t.Error("the coordinator and worker duties are the coordinator and worker roles")
	}
}
