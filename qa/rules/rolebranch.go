package rules

import (
	"go/ast"
	"go/token"
	"go/types"

	"golang.org/x/tools/go/analysis"
)

// roleBranchNames are proto's role constants a branch must not be made on: a role that is neither
// of them falls into the other's branch.
var roleBranchNames = []string{"RoleCoordinator", "RoleWorker"}

const roleBranchMessage = "a role branched on or defaulted by proto's role constant (project_role_branch): ask internal/roles (ForSeat, IsCoordinator, IsWorker), so a third role is not taken for a worker"

// RoleBranch forbids branching on, or defaulting a variable to, proto's coordinator and worker
// role constants outside proto and internal/roles.
var RoleBranch = &analysis.Analyzer{
	Name: "project_role_branch",
	Doc: `project_role_branch flags, in a non-test file of teamchat's module outside package proto and
package internal/roles, a comparison (== or !=) or a switch case that names proto.RoleCoordinator or
proto.RoleWorker, and an assignment or definition whose right side is one of them.

A role compared with the coordinator's or the worker's constant sends every other role down the
other branch, and a role defaulted to the worker and set to the coordinator when a condition holds
cannot name a third. Both made a new role (the liaison, the reviewer) a worker without anyone
choosing it. internal/roles answers those questions in one place, so adding a role is one edit.

Not caught: a role read through a local constant or a variable that holds the constant, a
composite literal or a call argument (a role written to the wire is not a branch), and test files.

How to fix: ask internal/roles: ForSeat(isCoordinator), IsCoordinator(role), IsWorker(role).`,
	Run:        perPass(runRoleBranch),
	ResultType: noResultType,
}

func runRoleBranch(pass *analysis.Pass) {
	if !inModule(pass.Pkg.Path()) || inTree(pass.Pkg.Path(), "proto") || inTree(pass.Pkg.Path(), "internal/roles") {
		return
	}
	for _, f := range pass.Files {
		if isTestFile(pass, f) {
			continue
		}
		ast.Inspect(f, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.BinaryExpr:
				if n.Op == token.EQL || n.Op == token.NEQ {
					reportRoleBranch(pass, n.X)
					reportRoleBranch(pass, n.Y)
				}
			case *ast.CaseClause:
				for _, e := range n.List {
					reportRoleBranch(pass, e)
				}
			case *ast.AssignStmt:
				for _, e := range n.Rhs {
					reportRoleBranch(pass, e)
				}
			}
			return true
		})
	}
}

// reportRoleBranch reports e when it names proto's coordinator or worker role constant.
func reportRoleBranch(pass *analysis.Pass, e ast.Expr) {
	var id *ast.Ident
	switch e := ast.Unparen(e).(type) {
	case *ast.SelectorExpr:
		id = e.Sel
	case *ast.Ident:
		id = e
	default:
		return
	}
	c, ok := pass.TypesInfo.Uses[id].(*types.Const)
	if !ok || c.Pkg() == nil || !ownedBy(c.Pkg().Path(), "proto") {
		return
	}
	for _, name := range roleBranchNames {
		if c.Name() == name {
			pass.Reportf(e.Pos(), "%s", roleBranchMessage)
			return
		}
	}
}
