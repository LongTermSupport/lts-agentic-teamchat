package rules

import (
	"go/ast"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
)

const leakCheckOnceMessage = "leak check registered again in one test (project_leakcheck_once): the later check judges while what the earlier one covers still runs; give each case its own subtest, or build the second world without the check"

// LeakCheckOnce forbids a second registration of the leak check in one test.
var LeakCheckOnce = &analysis.Analyzer{
	Name: "project_leakcheck_once",
	Doc: `project_leakcheck_once flags, in a _test.go file of teamchat's module, a call that registers
the leak check inside a loop, or after another such call within the block, case or function body
that holds the earlier one.

A call registers it when it is testkit/leakcheck.Check, or a function of the same package that
calls one that does. Each registration judges at the test's end, so a later one judges while what
an earlier one covers still runs, and reports a goroutine that code starts late (issue 176).

A function literal is its own body, so a subtest per case is clean.

Not caught: a helper of another package; a call through a value; a second call after the if or
case that holds the first; a subtest that registers again under a parent that has registered.
A call in a for statement's header is reported as inside the loop, though it may run once.`,
	Run:        perPass(runLeakCheckOnce),
	ResultType: noResultType,
}

func runLeakCheckOnce(pass *analysis.Pass) {
	if !inModule(pass.Pkg.Path()) {
		return
	}
	registers := registering(pass)
	for _, f := range pass.Files {
		if !isTestFile(pass, f) {
			continue
		}
		ast.Inspect(f, func(n ast.Node) bool {
			switch fn := n.(type) {
			case *ast.FuncDecl:
				if fn.Body != nil {
					judgeLeakChecks(pass, fn.Body, registers)
				}
			case *ast.FuncLit:
				judgeLeakChecks(pass, fn.Body, registers)
			}
			return true
		})
	}
}

// isLeakCheck is whether f is testkit/leakcheck.Check.
func isLeakCheck(f *types.Func) bool {
	return f != nil && f.Name() == "Check" && f.Pkg() != nil && strings.HasSuffix(f.Pkg().Path(), "/testkit/leakcheck")
}

// registering is the package's functions that register the leak check, directly or through one
// another. A call in a function literal is not the function's own.
func registering(pass *analysis.Pass) map[*types.Func]bool {
	out := map[*types.Func]bool{}
	for grew := true; grew; {
		grew = false
		for _, f := range pass.Files {
			for _, d := range f.Decls {
				fd, ok := d.(*ast.FuncDecl)
				if !ok || fd.Body == nil {
					continue
				}
				obj, ok := pass.TypesInfo.Defs[fd.Name].(*types.Func)
				if ok && !out[obj] && callsLeakCheck(pass, fd.Body, out) {
					out[obj], grew = true, true
				}
			}
		}
	}
	return out
}

// callsLeakCheck is whether body itself calls the leak check or a function in registers.
func callsLeakCheck(pass *analysis.Pass, body *ast.BlockStmt, registers map[*types.Func]bool) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		if _, lit := n.(*ast.FuncLit); lit {
			return false
		}
		if call, ok := n.(*ast.CallExpr); ok {
			fn := calledFunc(pass, call)
			found = found || isLeakCheck(fn) || registers[fn]
		}
		return !found
	})
	return found
}

// judgeLeakChecks reports, in one function body, a registering call inside a loop, and one that
// follows another within the block that holds the earlier one.
func judgeLeakChecks(pass *analysis.Pass, body *ast.BlockStmt, registers map[*types.Func]bool) {
	var stack, earlier []ast.Node // earlier: the innermost block of each registering call seen
	ast.Inspect(body, func(n ast.Node) bool {
		if n == nil {
			stack = stack[:len(stack)-1]
			return true
		}
		if _, lit := n.(*ast.FuncLit); lit {
			return false
		}
		stack = append(stack, n)
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		if fn := calledFunc(pass, call); !isLeakCheck(fn) && !registers[fn] {
			return true
		}
		var block ast.Node = body
		again := false
		for _, a := range stack {
			switch a.(type) {
			case *ast.ForStmt, *ast.RangeStmt:
				again = true
			case *ast.BlockStmt, *ast.CaseClause, *ast.CommClause:
				block = a
			}
		}
		for _, b := range earlier {
			again = again || (b.Pos() <= call.Pos() && call.End() <= b.End())
		}
		earlier = append(earlier, block)
		if again {
			pass.Reportf(call.Pos(), "%s", leakCheckOnceMessage)
		}
		return true
	})
}
