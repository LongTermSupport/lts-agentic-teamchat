package rules

import (
	"go/ast"

	"golang.org/x/tools/go/analysis"
)

const testWaitMessage = "unbounded wait (project_test_wait_unbounded): t.Context().Done() closes only when the test ends, so an event that never comes holds the package to its timeout; wait on testwait.Done(t), or add a timer arm to the select"

// TestWaitUnbounded forbids a test's wait whose only way out is the end of the test itself.
var TestWaitUnbounded = &analysis.Analyzer{
	Name: "project_test_wait_unbounded",
	Doc: `project_test_wait_unbounded flags, in a _test.go file of teamchat's module, a call to Done on
the result of t.Context() (testing.T, B, F or TB), the channel of a wait.

That channel closes when the test ends. A test waiting for an event on it, in a select beside
the event's channel or alone, has no way out but the event or the end of the test, so when the
code under test loses the event the test blocks until the package's timeout (30 minutes), with a
goroutine dump that names no assertion: teamsync's TestQX7ARedactionMetAfterTheBuildsStartBuildsAgain
sat in a sync long poll for 29 minutes (issue 104). The class is a test that waits on state
background work still changes; this rule is its narrow, syntactic part.

A select with a timer arm (time.After, time.Tick, or the C of a Timer or Ticker) is bounded by it
and not flagged, whatever else it receives.

Not caught: the context kept in a variable (ctx := t.Context(); <-ctx.Done()); a wait on a
channel or a WaitGroup with no context at all; a wait inside a helper that takes a context from
its caller; a bound that is a timer in another function. Timing assumptions that are not waits
(a count read while background work still sends, issues 84 and 90) are not expressible here.

How to fix: wait on testwait.Done(t), which closes at the test's end or when testwait.Budget has
run out, and fall through to the failure the wait already has.`,
	Run:        perPass(runTestWaitUnbounded),
	ResultType: noResultType,
}

func runTestWaitUnbounded(pass *analysis.Pass) {
	if !inModule(pass.Pkg.Path()) {
		return
	}
	for _, f := range pass.Files {
		if !isTestFile(pass, f) {
			continue
		}
		var bounded []*ast.SelectStmt
		ast.Inspect(f, func(n ast.Node) bool {
			if sel, ok := n.(*ast.SelectStmt); ok && hasTimerCase(pass, sel) {
				bounded = append(bounded, sel)
			}
			return true
		})
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || !isContextDone(pass, call) {
				return true
			}
			for _, sel := range bounded {
				if sel.Pos() <= call.Pos() && call.End() <= sel.End() {
					return true
				}
			}
			pass.Reportf(call.Pos(), "%s", testWaitMessage)
			return true
		})
	}
}

// hasTimerCase is whether one of the select's cases receives from a timer.
func hasTimerCase(pass *analysis.Pass, sel *ast.SelectStmt) bool {
	for _, stmt := range sel.Body.List {
		if clause, ok := stmt.(*ast.CommClause); ok && timerCase(pass, clause) {
			return true
		}
	}
	return false
}

// isContextDone is whether call is Done on the result of a testing Context call.
func isContextDone(pass *analysis.Pass, call *ast.CallExpr) bool {
	done, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || done.Sel.Name != "Done" {
		return false
	}
	inner, ok := done.X.(*ast.CallExpr)
	if !ok {
		return false
	}
	fn := calledFunc(pass, inner)
	return fn != nil && fn.Name() == "Context" && fn.Pkg() != nil && fn.Pkg().Path() == "testing"
}
