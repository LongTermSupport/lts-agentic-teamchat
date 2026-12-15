package rules

import (
	"go/ast"
	"go/constant"
	"time"

	"golang.org/x/tools/go/analysis"
)

// longAdvance is the shortest span of one Advance the rule flags.
const longAdvance = 24 * time.Hour

// FakeClockSpan forbids a test advancing a fake clock by a long constant span in one step.
var FakeClockSpan = &analysis.Analyzer{
	Name: "project_fakeclock_span",
	Doc: `project_fakeclock_span flags, in a _test.go file, a call of a fake clock's Advance whose
argument is a constant duration of a day or more.

A fake clock's Advance fires every timer that falls due inside the span, and fires a timer that
re-arms itself once for each period. The member engine arms a one-minute status heartbeat while
a team is held, and each firing writes the status file by rename: advancing eight days in one
step is about eleven and a half thousand writes. TestASignalHoldEndsWithItsTime took 9 seconds
on a quiet machine and 70 seconds on a loaded CI runner, and failed there (issue 135).

A fake clock is a type whose method set has Advance(time.Duration). The argument is judged when
the compiler can evaluate it (a literal, a named constant, an expression of them); a duration
held in a variable or computed at run time is not.

Not caught: the span in a variable; the clock held behind an interface that has no Advance; a
number of short advances in a loop that add up to a long span.

How to fix: when the code under test reads the wall clock for the span (a signal's end, a
certificate's validity), move the wall clock alone: StepWall(span.Milliseconds()), which fires
no timer. When it reads the boot clock, advance in steps that fire only what the test is about,
or hold the periodic timer's owner out of the world.`,
	Run:        perPass(runFakeClockSpan),
	ResultType: noResultType,
}

func runFakeClockSpan(pass *analysis.Pass) {
	for _, f := range pass.Files {
		if !isTestFile(pass, f) {
			continue
		}
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) != 1 {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != "Advance" || fakeClockMethod(pass, sel) == nil {
				return true
			}
			tv, known := pass.TypesInfo.Types[call.Args[0]]
			if !known || tv.Value == nil || tv.Value.Kind() != constant.Int {
				return true
			}
			span, exact := constant.Int64Val(tv.Value)
			if exact && time.Duration(span) >= longAdvance {
				pass.Reportf(call.Pos(), "advances the fake clock by %s in one step (project_fakeclock_span): every timer in the span fires, a heartbeat once per period; move the wall clock alone with StepWall", time.Duration(span))
			}
			return true
		})
	}
}
