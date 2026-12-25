package rules

import (
	"go/ast"
	"go/types"

	"golang.org/x/tools/go/analysis"
)

// GoschedLoop forbids a test waiting by a loop of runtime.Gosched calls.
var GoschedLoop = &analysis.Analyzer{
	Name: "project_gosched_loop",
	Doc: `project_gosched_loop flags, in a _test.go file of teamchat's module, a call of
runtime.Gosched inside a for or range statement (its condition, post statement or body, or a range
body) within the same function, not inside a function literal the loop only calls.

Class: a test whose wait is bounded by a count of scheduler yields instead of by an event or a
deadline. The time a count of yields allows is whatever the runner makes of it: on a loaded host
the goroutine the test waits for is not scheduled within them, and the test fails although nothing
is wrong, with a message ("no request") that names the symptom and not the slowness (issue 201:
teamsync's announce test, 500 looks of 50000 yields, failed after 272 s on a runner that took 188 s
for another package). A wait that is a function of runner speed is a flake by construction.

Not flagged: one yield outside any loop (a nudge, not a wait); a loop that does not yield; a
function literal that only yields, however a loop calls it; a for statement's init, which runs
once; a file that is not a test file.
Not caught: a yield through a helper a loop calls; a yield in a named function a loop calls; a
Gosched method value stored and called in a loop; a wait by a count of time.Sleep calls (a loop of
sleeps is a bound of its own and is another rule's).

How to fix: wait on the event the code under test signals. The fake raises a counted signal
(testwait.Counter.Add) and the test waits on it (Counter.Await), which blocks on a channel up to a
real bound and reports by name what it waited for.`,
	Run:        perPass(runGoschedLoop),
	ResultType: noResultType,
}

const msgGoschedLoop = "wait by a count of yields (project_gosched_loop): wait on the event the code under test signals with testwait.Counter.Await, up to a real bound"

func runGoschedLoop(pass *analysis.Pass) {
	if !inModule(pass.Pkg.Path()) {
		return
	}
	for _, f := range pass.Files {
		if !isTestFile(pass, f) {
			continue
		}
		flagYields(pass, f, false)
	}
}

// flagYields reports each runtime.Gosched call under n that lies in a loop. A function literal
// starts again outside any loop, as it runs when it is called, not where it is written.
func flagYields(pass *analysis.Pass, n ast.Node, inLoop bool) {
	ast.Inspect(n, func(c ast.Node) bool {
		switch x := c.(type) {
		case *ast.FuncLit:
			flagYields(pass, x.Body, false)
			return false
		case *ast.ForStmt:
			if x.Init != nil {
				flagYields(pass, x.Init, inLoop)
			}
			if x.Cond != nil {
				flagYields(pass, x.Cond, true)
			}
			if x.Post != nil {
				flagYields(pass, x.Post, true)
			}
			flagYields(pass, x.Body, true)
			return false
		case *ast.RangeStmt:
			flagYields(pass, x.X, inLoop)
			flagYields(pass, x.Body, true)
			return false
		case *ast.CallExpr:
			if inLoop && isGosched(pass, x) {
				pass.Reportf(x.Pos(), msgGoschedLoop)
			}
		}
		return true
	})
}

func isGosched(pass *analysis.Pass, call *ast.CallExpr) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	fn, ok := pass.TypesInfo.Uses[sel.Sel].(*types.Func)
	return ok && fn.Pkg() != nil && fn.Pkg().Path() == "runtime" && fn.Name() == "Gosched"
}
