// Package roles holds the closed set of a team's roles and each role's contract as data (Plan
// 00003). A role is named here once: proto's roster values and the declaration's duties are
// checked against this set by this package's tests, so none can drift from it.
//
// Only the coordinator and the worker are on the wire today; the reviewer, the outside collaborator
// and the deployer follow the upgrade-first rule of the plan, every decoder learning them before any
// writer writes one.
package roles

import (
	"github.com/LongTermSupport/lts-agentic-teamchat/duty"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/modelladder"
)

// Role is a team role, spelt as the roster spells it.
type Role string

// The roles.
const (
	Coordinator  Role = "coordinator"
	Worker       Role = "worker"
	Reviewer     Role = "reviewer"
	Collaborator Role = "collaborator"
	Deployer     Role = "deployer"
)

// All is every role, in the order a table lists them.
var All = []Role{Coordinator, Worker, Reviewer, Collaborator, Deployer}

// Contract is what a role is: whether the roster carries it yet, whether it needs a host
// session (D6), and its model floors (D3, D4). A zero floor is none.
type Contract struct {
	Role      Role
	OnWire    bool
	NeedsHost bool
	// Default and Absolute are the floor a team gets when it declares none, and the floor no team
	// may go below.
	Default, Absolute modelladder.Floor
}

// DefaultFloor is the floor a team gets for the role when it declares none, if the role has one.
func (c Contract) DefaultFloor() (modelladder.Floor, bool) {
	return c.Default, c.Default.Family != 0
}

// AbsoluteFloor is the floor no team may declare below, if the role has one.
func (c Contract) AbsoluteFloor() (modelladder.Floor, bool) {
	return c.Absolute, c.Absolute.Family != 0
}

// contracts is the contract of every role. The deployer's default is opus 5.5 at medium and its
// absolute floor is sonnet at medium: the smallest family never deploys (D3). No other role has a
// floor at rollout, so no existing coordinator is demoted by an upgrade (D4).
var contracts = []Contract{
	{Role: Coordinator, OnWire: true},
	{Role: Worker, OnWire: true},
	{Role: Reviewer},
	{Role: Collaborator},
	{
		Role:      Deployer,
		NeedsHost: true,
		Default:   modelladder.Floor{Family: modelladder.Opus, Versioned: true, Major: 5, Minor: 5, Effort: modelladder.Medium},
		Absolute:  modelladder.Floor{Family: modelladder.Sonnet, Effort: modelladder.Medium},
	},
}

// ContractOf is the contract of r, and whether r is a role.
func ContractOf(r Role) (Contract, bool) {
	for _, c := range contracts {
		if c.Role == r {
			return c, true
		}
	}
	return Contract{}, false
}

// Parse is the role s names, exactly spelt.
func Parse(s string) (Role, bool) {
	for _, r := range All {
		if string(r) == s {
			return r, true
		}
	}
	return "", false
}

// OfDuty is the role a seat of duty d has on the wire: the coordinator duty is the coordinator role,
// and the worker and host duties are workers (a host seat is a worker unless it is declared a
// deployer).
func OfDuty(d duty.Duty) Role {
	if d == duty.Coordinator {
		return Coordinator
	}
	return Worker
}
