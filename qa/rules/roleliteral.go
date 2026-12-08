package rules

import (
	"go/ast"
	"go/constant"
	"go/token"

	"golang.org/x/tools/go/analysis"
)

// roleLiterals are the wire roles a literal must not name in a comparison: proto.RoleCoordinator,
// proto.RoleWorker and proto.RoleProbe name them.
var roleLiterals = []string{"coordinator", "worker", "probe"}

const roleLiteralMessage = "role named by a literal (project_role_literal): compare against proto's role constants, so a role is named in one place and cannot drift"

// RoleLiteral forbids comparing a role by its string literal.
var RoleLiteral = &analysis.Analyzer{
	Name: "project_role_literal",
	Doc: `project_role_literal flags, in a non-test file of teamchat's module, a comparison (== or !=) or a
switch case in which one operand is the string literal "coordinator", "worker" or "probe", the
wire roles.

A role named by a literal in a comparison is a second place that knows the role set. When the set
grows (reviewer, collaborator and deployer are planned, plan 00003) every such place must be found
by hand, and one that is missed treats a new role as an unknown or, worse, as a worker. Naming
the role by proto.RoleCoordinator, proto.RoleWorker or proto.RoleProbe keeps one place.

Test files are not judged: they spell the expected value, the oracle the constants are checked
against. A literal that is only assigned, passed or logged is not a comparison.

Not caught: a role compared through a local constant or a variable holding the literal; a role
read from a switch on a different expression shape (a map lookup); other roles than the three.

How to fix: compare against proto.RoleCoordinator, proto.RoleWorker or proto.RoleProbe.`,
	Run:        perPass(runRoleLiteral),
	ResultType: noResultType,
}

func runRoleLiteral(pass *analysis.Pass) {
	if !inModule(pass.Pkg.Path()) {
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
					reportRoleLiteral(pass, n.X)
					reportRoleLiteral(pass, n.Y)
				}
			case *ast.CaseClause:
				for _, e := range n.List {
					reportRoleLiteral(pass, e)
				}
			}
			return true
		})
	}
}

// reportRoleLiteral reports e when it is a string literal that is a role.
func reportRoleLiteral(pass *analysis.Pass, e ast.Expr) {
	lit, ok := e.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return
	}
	tv, ok := pass.TypesInfo.Types[lit]
	if !ok || tv.Value == nil || tv.Value.Kind() != constant.String {
		return
	}
	for _, role := range roleLiterals {
		if constant.StringVal(tv.Value) == role {
			pass.Reportf(lit.Pos(), "%s", roleLiteralMessage)
			return
		}
	}
}
