package rules

import (
	"go/ast"
	"go/token"
	"go/types"

	"golang.org/x/tools/go/analysis"
)

// GoschedLoop forbids a test waiting by a loop of runtime.Gosched calls.
var GoschedLoop = &analysis.Analyzer{
	Name: "project_gosched_loop",
	Doc: `project_gosched_loop flags, in a _test.go file of teamchat's module, a yield inside a
loop: a for or range statement (its condition, post statement or body, or a range body), or the
span of a backward goto, in the same function.

Class: a test whose wait is bounded by a count of scheduler yields instead of by an event or a
deadline. The time a count of yields allows is whatever the runner makes of it: on a loaded host
the goroutine the test waits for is not scheduled within them, and the test fails although nothing
is wrong, with a message that names the symptom and not the slowness (issue 201). A wait that is a
function of runner speed is a flake by construction.

A yield is a call of runtime.Gosched however it is spelled (by its function object, so an import
alias and a dot import count), a call of a function the package declares whose own body calls it, a
call of a local variable assigned a function literal that calls it or the Gosched value itself, and
a function literal that calls it and is invoked where it is written.

Not flagged: one yield outside any loop (a nudge, not a wait); a loop that does not yield; a goroutine
started in a loop; a for statement's init, which runs once; a file that is not a test file.
Not caught: a helper that only calls another helper; a yield reached through a field, a parameter
or an interface; a wait by a count of time.Sleep calls or timer reads, which is a bound of its own
and which this rule does not judge; a test file excluded by a build tag the gate does not compile
with (a pass sees only the files compiled under its tags).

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
	s := &yieldScan{pass: pass, yielders: yieldingObjects(pass), seen: map[token.Pos]bool{}}
	for _, f := range pass.Files {
		if !isTestFile(pass, f) {
			continue
		}
		s.loops(f, false)
		s.gotos(f)
	}
}

type yieldScan struct {
	pass     *analysis.Pass
	yielders map[types.Object]bool
	seen     map[token.Pos]bool
}

func (s *yieldScan) report(pos token.Pos) {
	if s.seen[pos] {
		return
	}
	s.seen[pos] = true
	s.pass.Reportf(pos, msgGoschedLoop)
}

// loops reports each yield under n that lies in a for or range statement. A function literal
// starts again outside any loop, as it runs when it is called, not where it is written; a call
// that runs it where it is written is a yield of its own.
func (s *yieldScan) loops(n ast.Node, inLoop bool) {
	ast.Inspect(n, func(c ast.Node) bool {
		switch x := c.(type) {
		case *ast.FuncLit:
			s.loops(x.Body, false)
			return false
		case *ast.GoStmt:
			s.loops(x.Call.Fun, false)
			for _, a := range x.Call.Args {
				s.loops(a, inLoop)
			}
			return false
		case *ast.ForStmt:
			if x.Init != nil {
				s.loops(x.Init, inLoop)
			}
			if x.Cond != nil {
				s.loops(x.Cond, true)
			}
			if x.Post != nil {
				s.loops(x.Post, true)
			}
			s.loops(x.Body, true)
			return false
		case *ast.RangeStmt:
			s.loops(x.X, inLoop)
			s.loops(x.Body, true)
			return false
		case *ast.CallExpr:
			if inLoop && s.isYield(x) {
				s.report(x.Pos())
			}
		}
		return true
	})
}

// gotos reports each yield between a label and a goto that jumps back to it, in one function.
func (s *yieldScan) gotos(f *ast.File) {
	ast.Inspect(f, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.FuncDecl:
			if x.Body != nil {
				s.gotoScope(x.Body)
			}
		case *ast.FuncLit:
			s.gotoScope(x.Body)
		}
		return true
	})
}

func (s *yieldScan) gotoScope(body *ast.BlockStmt) {
	labels := map[string]token.Pos{}
	var jumps []*ast.BranchStmt
	var yields []*ast.CallExpr
	ast.Inspect(body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.FuncLit, *ast.GoStmt:
			return false
		case *ast.LabeledStmt:
			labels[x.Label.Name] = x.Pos()
		case *ast.BranchStmt:
			if x.Tok == token.GOTO && x.Label != nil {
				jumps = append(jumps, x)
			}
		case *ast.CallExpr:
			if s.isYield(x) {
				yields = append(yields, x)
			}
		}
		return true
	})
	for _, j := range jumps {
		from, ok := labels[j.Label.Name]
		if !ok || from >= j.Pos() {
			continue
		}
		for _, y := range yields {
			if from <= y.Pos() && y.Pos() <= j.Pos() {
				s.report(y.Pos())
			}
		}
	}
}

// isYield is whether the call yields: runtime.Gosched by its function object, a function the
// package declares or a local variable that yields when called, or a literal that yields and is
// called where it is written.
func (s *yieldScan) isYield(call *ast.CallExpr) bool {
	fun := ast.Unparen(call.Fun)
	if lit, ok := fun.(*ast.FuncLit); ok {
		return bodyYields(s.pass, lit.Body)
	}
	obj := referencedObject(s.pass, fun)
	return isGoschedObject(obj) || (obj != nil && s.yielders[obj])
}

// yieldingObjects are the functions the package declares, and the local variables it assigns a
// function literal or the Gosched value, that yield when called.
func yieldingObjects(pass *analysis.Pass) map[types.Object]bool {
	out := map[types.Object]bool{}
	for _, f := range pass.Files {
		ast.Inspect(f, func(n ast.Node) bool {
			markYielder(pass, out, n)
			return true
		})
	}
	return out
}

// markYielder adds to out what the node declares or assigns that yields when called.
func markYielder(pass *analysis.Pass, out map[types.Object]bool, n ast.Node) {
	mark := func(id *ast.Ident, rhs ast.Expr) {
		if obj := pass.TypesInfo.ObjectOf(id); obj != nil && yieldsWhenCalled(pass, rhs) {
			out[obj] = true
		}
	}
	switch x := n.(type) {
	case *ast.FuncDecl:
		if x.Body != nil && bodyYields(pass, x.Body) {
			if obj := pass.TypesInfo.ObjectOf(x.Name); obj != nil {
				out[obj] = true
			}
		}
	case *ast.AssignStmt:
		if len(x.Lhs) != len(x.Rhs) {
			return
		}
		for i, l := range x.Lhs {
			if id, ok := l.(*ast.Ident); ok {
				mark(id, x.Rhs[i])
			}
		}
	case *ast.ValueSpec:
		if len(x.Names) != len(x.Values) {
			return
		}
		for i, id := range x.Names {
			mark(id, x.Values[i])
		}
	}
}

func yieldsWhenCalled(pass *analysis.Pass, e ast.Expr) bool {
	e = ast.Unparen(e)
	if lit, ok := e.(*ast.FuncLit); ok {
		return bodyYields(pass, lit.Body)
	}
	return isGoschedObject(referencedObject(pass, e))
}

// bodyYields is whether the body calls runtime.Gosched itself, not in a function literal it holds.
func bodyYields(pass *analysis.Pass, body *ast.BlockStmt) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.CallExpr:
			if isGoschedObject(referencedObject(pass, ast.Unparen(x.Fun))) {
				found = true
			}
		}
		return !found
	})
	return found
}

// referencedObject is the object an identifier, or the selector of a qualified name, uses.
func referencedObject(pass *analysis.Pass, e ast.Expr) types.Object {
	switch x := e.(type) {
	case *ast.Ident:
		return pass.TypesInfo.Uses[x]
	case *ast.SelectorExpr:
		return pass.TypesInfo.Uses[x.Sel]
	}
	return nil
}

func isGoschedObject(obj types.Object) bool {
	fn, ok := obj.(*types.Func)
	return ok && fn.Pkg() != nil && fn.Pkg().Path() == "runtime" && fn.Name() == "Gosched"
}
