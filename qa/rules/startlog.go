package rules

import (
	"go/ast"
	"go/token"
	"go/types"

	"golang.org/x/tools/go/analysis"
)

// linkPkg is the package of the link, whose keeper dispatch is the member's start path.
const linkPkg = "internal/member/link"

// startPathFunctions are the functions an error of the member's start path surfaces in: each
// message of the keeper (the desired membership, an add, a refused add) and the seat's team added.
var startPathFunctions = []allowance{
	{pkg: linkPkg, fn: "link.dispatch", reason: "each keeper message at start: the desired membership, a refused add, an add"},
	{pkg: linkPkg, fn: "link.add", reason: "a seat's team given to the engine: a failure leaves the seat without that team"},
}

// StartErrorOnlyLogged flags an error of the start path that is logged and nothing more.
var StartErrorOnlyLogged = newStartErrorOnlyLogged(startPathFunctions)

func newStartErrorOnlyLogged(fns []allowance) *analysis.Analyzer {
	return &analysis.Analyzer{
		Name: "project_start_error_only_logged",
		Doc: `project_start_error_only_logged flags, in the start-path functions named in the
startPathFunctions table of the rules package, an error that is only logged: one given straight
to logErr, or tested by an if whose body does nothing but call logf or logErr.

A start-up step whose failure is logged and passed over leaves the member in a state that looks
healthy: a seat whose session or team was never registered shows online and receives nothing
(issue 112). The failure must be retried, returned, counted or surfaced in the seat's status.

How to fix: return the error, retry it with a bound, or record it where status and the
coordinator's notice read it; a log line may stay beside that, never instead of it.`,
		Run: perPass(func(pass *analysis.Pass) {
			runStartErrorOnlyLogged(pass, fns)
		}),
		ResultType: noResultType,
	}
}

const startErrorMessage = "an error of the start path is only logged (project_start_error_only_logged): retry it, return it or surface it"

func runStartErrorOnlyLogged(pass *analysis.Pass, fns []allowance) {
	if !ownedBy(pass.Pkg.Path(), linkPkg) {
		return
	}
	for _, f := range pass.Files {
		if isTestFile(pass, f) {
			continue
		}
		for _, decl := range f.Decls {
			fn := funcName(decl)
			if fn == "" || !allowedIn(pass, fn, fns) {
				continue
			}
			ast.Inspect(decl, func(n ast.Node) bool {
				switch s := n.(type) {
				case *ast.CallExpr:
					if errorGivenToLogErr(pass, s) {
						pass.Reportf(s.Pos(), startErrorMessage)
					}
				case *ast.IfStmt:
					if testsErrorAndOnlyLogs(s) {
						pass.Reportf(s.Pos(), startErrorMessage)
					}
				}
				return true
			})
		}
	}
}

// errorGivenToLogErr is whether call is x.logErr(what, f()) with f returning the error.
func errorGivenToLogErr(pass *analysis.Pass, call *ast.CallExpr) bool {
	if !calls(call, "logErr") || len(call.Args) != 2 {
		return false
	}
	inner, ok := call.Args[1].(*ast.CallExpr)
	return ok && isErrorType(pass.TypesInfo.TypeOf(inner))
}

// testsErrorAndOnlyLogs is whether the if is `err != nil` and its body is only logf or logErr calls.
func testsErrorAndOnlyLogs(s *ast.IfStmt) bool {
	cond, ok := s.Cond.(*ast.BinaryExpr)
	if !ok || cond.Op != token.NEQ || !isNil(cond.Y) || len(s.Body.List) == 0 {
		return false
	}
	for _, st := range s.Body.List {
		es, isExpr := st.(*ast.ExprStmt)
		if !isExpr {
			return false
		}
		call, isCall := es.X.(*ast.CallExpr)
		if !isCall || (!calls(call, "logf") && !calls(call, "logErr")) {
			return false
		}
	}
	return true
}

// calls is whether call is a method call named name.
func calls(call *ast.CallExpr, name string) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	return ok && sel.Sel.Name == name
}

func isNil(e ast.Expr) bool {
	id, ok := e.(*ast.Ident)
	return ok && id.Name == "nil"
}

// isErrorType is whether t is the predeclared error.
func isErrorType(t types.Type) bool {
	return t != nil && types.Identical(t, types.Universe.Lookup("error").Type())
}
