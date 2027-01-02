package rules

import (
	"go/ast"
	"go/constant"
	"go/types"
	"strings"
	"time"

	"golang.org/x/tools/go/analysis"
)

const testWaitShortMessage = "short wait budget (project_test_wait_short): a loaded runner outlasts a budget of seconds although the code is right; wait on testwait.Done(t), or give a context testwait.Budget; a span meant to run out is testwait.Window"

// testWaitBudget is testwait.Budget, the shortest wait budget a test names itself.
const testWaitBudget = 5 * time.Minute

// TestWaitShort forbids a test's wait on an event under a wall-clock budget of seconds.
var TestWaitShort = &analysis.Analyzer{
	Name: "project_test_wait_short",
	Doc: `project_test_wait_short flags, in a _test.go file of teamchat's module, a constant
time.Duration of a second or more and below testwait.Budget handed to time.After, time.NewTimer,
time.NewTicker, time.Tick, time.AfterFunc, time.Sleep, context.WithTimeout,
context.WithTimeoutCause, testwait's DoneWithin, Await or Within, or a function of the package's
test files that hands its parameter to one of these.

Such a budget is a guess at how long a loaded runner takes: the test fails when the guess is
short although the code is right (issue 135).

Not flagged: a sub-second duration, which is the cadence of a poll or the window of a check that
something has not happened.

Not caught: a budget held in a variable, or computed from a parameter before it reaches the
wait; one handed to Timer.Reset, context.WithDeadline or a function literal; one a production
package declares and a test reaches through a function there.

How to fix: wait on testwait.Done(t), or bound a context by testwait.Budget. A span that is
meant to run out (a watch for what must not happen, a hold, a sleep) is a receive from
testwait.Window.`,
	Run:        perPass(runTestWaitShort),
	ResultType: noResultType,
}

func runTestWaitShort(pass *analysis.Pass) {
	if !inModule(pass.Pkg.Path()) {
		return
	}
	waiters := waitingHelpers(pass)
	for _, f := range pass.Files {
		if !isTestFile(pass, f) {
			continue
		}
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			fn := calledFunc(pass, call)
			for i, arg := range call.Args {
				if (takesWaitBudget(fn) || waiters[fn][i]) && isShortDuration(pass, arg) {
					pass.Reportf(arg.Pos(), "%s", testWaitShortMessage)
				}
			}
			return true
		})
	}
}

// waitingHelpers is, for the functions of the package's test files, the positions of the
// parameters each hands on to a wait, directly or through another of them.
func waitingHelpers(pass *analysis.Pass) map[*types.Func]map[int]bool {
	var decls []*ast.FuncDecl
	for _, f := range pass.Files {
		if !isTestFile(pass, f) {
			continue
		}
		for _, d := range f.Decls {
			if fd, ok := d.(*ast.FuncDecl); ok && fd.Body != nil {
				decls = append(decls, fd)
			}
		}
	}
	waiters := map[*types.Func]map[int]bool{}
	for grew := true; grew; {
		grew = false
		for _, fd := range decls {
			fn, ok := pass.TypesInfo.Defs[fd.Name].(*types.Func)
			if ok && addWaitParams(pass, fd, fn, waiters) {
				grew = true
			}
		}
	}
	return waiters
}

// addWaitParams records the parameters of fn that fd's body gives to a wait, and is whether one
// of them was new.
func addWaitParams(pass *analysis.Pass, fd *ast.FuncDecl, fn *types.Func, waiters map[*types.Func]map[int]bool) bool {
	sig, ok := fn.Type().(*types.Signature)
	if !ok {
		return false
	}
	params := map[types.Object]int{}
	for i := range sig.Params().Len() {
		params[sig.Params().At(i)] = i
	}
	grew := false
	ast.Inspect(fd.Body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		callee := calledFunc(pass, call)
		for at, arg := range call.Args {
			id, ok := arg.(*ast.Ident)
			if !ok || !takesWaitBudget(callee) && !waiters[callee][at] {
				continue
			}
			if i, isParam := params[pass.TypesInfo.Uses[id]]; isParam && !waiters[fn][i] {
				if waiters[fn] == nil {
					waiters[fn] = map[int]bool{}
				}
				waiters[fn][i], grew = true, true
			}
		}
		return true
	})
	return grew
}

// takesWaitBudget is whether a duration handed to fn bounds a wait.
func takesWaitBudget(fn *types.Func) bool {
	if fn == nil || fn.Pkg() == nil {
		return false
	}
	// A method of time or context (Time.Add, Duration.Round) is arithmetic, not a wait.
	sig, ok := fn.Type().(*types.Signature)
	isFunc := ok && sig.Recv() == nil
	switch path := fn.Pkg().Path(); {
	case path == "time":
		switch fn.Name() {
		case "After", "NewTimer", "NewTicker", "Tick", "AfterFunc", "Sleep":
			return isFunc
		}
		return false
	case path == "context":
		return isFunc && (fn.Name() == "WithTimeout" || fn.Name() == "WithTimeoutCause")
	case strings.HasSuffix(path, "/internal/testwait"):
		return fn.Name() == "DoneWithin" || fn.Name() == "Await" || fn.Name() == "Within"
	}
	return false
}

// isShortDuration is whether arg is a constant time.Duration from a second up to, and not
// including, the budget.
func isShortDuration(pass *analysis.Pass, arg ast.Expr) bool {
	tv, ok := pass.TypesInfo.Types[arg]
	if !ok || tv.Value == nil {
		return false
	}
	named, ok := tv.Type.(*types.Named)
	if !ok || named.Obj().Pkg() == nil || named.Obj().Pkg().Path() != "time" || named.Obj().Name() != "Duration" {
		return false
	}
	ns, exact := constant.Int64Val(tv.Value)
	return exact && time.Duration(ns) >= time.Second && time.Duration(ns) < testWaitBudget
}
