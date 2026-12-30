package roles_test

import (
	"errors"
	"slices"
	"strings"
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
	want := []roles.Role{roles.Coordinator, roles.Worker, roles.Reviewer, roles.Collaborator, roles.Deployer, roles.Liaison}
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

func floorOf(t *testing.T, model string, effort modelladder.Effort) modelladder.Floor {
	t.Helper()
	f, err := modelladder.ParseFloor(model, effort)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func modelOf(t *testing.T, id string) modelladder.Model {
	t.Helper()
	m, err := modelladder.ParseModel(id)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// Plan 00003 Task 2.1: the floor in force is the team's declared one, else the contract's default,
// else none.
func TestEffectiveFloor(t *testing.T) {
	declared := map[roles.Role]modelladder.Floor{roles.Worker: floorOf(t, "sonnet", modelladder.High)}
	if f, ok := roles.EffectiveFloor(roles.Worker, declared); !ok || f != declared[roles.Worker] {
		t.Errorf("a declared floor: %+v, %v", f, ok)
	}
	if f, ok := roles.EffectiveFloor(roles.Deployer, declared); !ok || f != floorOf(t, "opus-5.5", modelladder.Medium) {
		t.Errorf("the deployer's default: %+v, %v", f, ok)
	}
	if f, ok := roles.EffectiveFloor(roles.Coordinator, declared); ok {
		t.Errorf("the coordinator has a floor at rollout: %+v", f)
	}
	if _, ok := roles.EffectiveFloor("probe", declared); ok {
		t.Error("an unknown role has a floor")
	}
}

// CheckAssign refuses a seat whose model or effort is below the role's floor, naming the role and the
// floor; a role with no floor takes any seat; an unknown role is refused.
func TestCheckAssign(t *testing.T) {
	declared := map[roles.Role]modelladder.Floor{roles.Worker: floorOf(t, "opus-5.5", modelladder.Medium)}
	cases := []struct {
		name   string
		role   roles.Role
		model  string
		effort modelladder.Effort
		err    error
	}{
		{"meets the declared floor", roles.Worker, "claude-opus-5-5", modelladder.Medium, nil},
		{"a higher family", roles.Worker, "claude-fable-5-2", modelladder.Medium, nil},
		{"an older version", roles.Worker, "claude-opus-5-2", modelladder.Medium, roles.ErrBelowFloor},
		{"a lower effort", roles.Worker, "claude-opus-5-5", modelladder.Low, roles.ErrBelowFloor},
		{"an effort not reported", roles.Worker, "claude-opus-5-5", modelladder.EffortUnknown, roles.ErrBelowFloor},
		{"no floor on the coordinator", roles.Coordinator, "claude-haiku-5-5", modelladder.Low, nil},
		{"the deployer's default", roles.Deployer, "claude-sonnet-5-5", modelladder.Medium, roles.ErrBelowFloor},
		{"the deployer meets its default", roles.Deployer, "claude-opus-5-5", modelladder.Medium, nil},
		{"an unknown role", "probe", "claude-opus-5-5", modelladder.Medium, roles.ErrNotARole},
	}
	for _, tc := range cases {
		err := roles.CheckAssign(tc.role, modelOf(t, tc.model), tc.effort, declared)
		if !errors.Is(err, tc.err) {
			t.Errorf("%s: error %v, want %v", tc.name, err, tc.err)
			continue
		}
		if errors.Is(tc.err, roles.ErrBelowFloor) && !strings.Contains(err.Error(), string(tc.role)) {
			t.Errorf("%s: the refusal %q does not name the role", tc.name, err)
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
	if !slices.Equal(onWire, []string{proto.RoleCoordinator, proto.RoleWorker, proto.RoleLiaison}) {
		t.Errorf("roles on the wire %v, want the roster's coordinator, worker and liaison", onWire)
	}
	for _, d := range duty.All {
		if r := roles.OfDuty(d); !contract(t, r).OnWire {
			t.Errorf("duty %q maps to %q, which is not a role on the wire", d, r)
		}
	}
	if roles.OfDuty(duty.Coordinator) != roles.Coordinator || roles.OfDuty(duty.Worker) != roles.Worker {
		t.Error("the coordinator and worker duties are the coordinator and worker roles")
	}
	if roles.OfDuty(duty.Liaison) != roles.Liaison || roles.OfDuty(duty.Host) != roles.Worker {
		t.Error("the liaison duty is the liaison role and a host seat is a worker")
	}
	if roles.OfDuty(duty.Standby) != roles.Worker {
		t.Error("a standby is a worker on the wire until the host tick makes it the coordinator")
	}
}

// Plan 00004 Task 1.3: one function gives the wire role of a seat from whether it is the team's
// coordinator and its duty, so no site decides a seat's role on its own.
func TestForDuty(t *testing.T) {
	cases := []struct {
		coordinator bool
		d           duty.Duty
		want        string
	}{
		{true, duty.Coordinator, proto.RoleCoordinator},
		{true, duty.Worker, proto.RoleCoordinator},
		// A coordinator-duty seat the roster has not promoted is a worker, so a change of
		// coordinator never writes two.
		{false, duty.Coordinator, proto.RoleWorker},
		{false, duty.Worker, proto.RoleWorker},
		{false, duty.Host, proto.RoleWorker},
		{false, duty.Liaison, proto.RoleLiaison},
		{false, duty.Standby, proto.RoleWorker},
		// A standby the roster has made the coordinator is the coordinator.
		{true, duty.Standby, proto.RoleCoordinator},
		{false, duty.Duty(""), proto.RoleWorker},
	}
	for _, c := range cases {
		if got := roles.ForDuty(c.coordinator, c.d); got != c.want {
			t.Errorf("ForDuty(%v, %q) = %q, want %q", c.coordinator, c.d, got, c.want)
		}
	}
}

// Plan 00004 Task 1.1: the wire roles are named in one place. A seat is a coordinator or a
// worker by this package's functions, so a role that is neither is never taken for a worker.
func TestSeatRoleFunctions(t *testing.T) {
	if roles.ForSeat(true) != proto.RoleCoordinator || roles.ForSeat(false) != proto.RoleWorker {
		t.Errorf("ForSeat names %q and %q", roles.ForSeat(true), roles.ForSeat(false))
	}
	for role, want := range map[string]struct{ coordinator, worker bool }{
		proto.RoleCoordinator: {coordinator: true},
		proto.RoleWorker:      {worker: true},
		proto.RoleProbe:       {},
		"reviewer":            {},
		"":                    {},
	} {
		if roles.IsCoordinator(role) != want.coordinator || roles.IsWorker(role) != want.worker {
			t.Errorf("%q: coordinator %v worker %v", role, roles.IsCoordinator(role), roles.IsWorker(role))
		}
	}
}

// Plan 00004 Task 4.1: the liaison is told apart by this package's function, never by comparing a
// wire role with a name written elsewhere.
func TestIsLiaison(t *testing.T) {
	for role, want := range map[string]bool{
		proto.RoleLiaison:     true,
		proto.RoleCoordinator: false,
		proto.RoleWorker:      false,
		proto.RoleProbe:       false,
		"":                    false,
	} {
		if got := roles.IsLiaison(role); got != want {
			t.Errorf("IsLiaison(%q) = %v, want %v", role, got, want)
		}
	}
}
