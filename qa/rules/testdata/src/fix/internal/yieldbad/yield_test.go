package yieldbad

import (
	"runtime"
	"testing"
)

var posted int

// The defect: the wait is a count of yields, so the time it allows is whatever the runner makes of
// them.
func TestThreeClauseCount(t *testing.T) {
	for i := 0; i < 50000 && posted < 1; i++ {
		runtime.Gosched() // want `wait by a count of yields \(project_gosched_loop\)`
	}
}

func TestConditionOnly(t *testing.T) {
	for posted < 1 {
		runtime.Gosched() // want `wait by a count of yields \(project_gosched_loop\)`
	}
}

func TestRangeOverInt(t *testing.T) {
	for range 500 {
		runtime.Gosched() // want `wait by a count of yields \(project_gosched_loop\)`
	}
}

func TestNestedLoops(t *testing.T) {
	for step := 0; step < 500; step++ {
		for i := 0; i < 50000; i++ {
			runtime.Gosched() // want `wait by a count of yields \(project_gosched_loop\)`
		}
	}
}

// A loop on state that calls a local function literal which yields is the same wait one name away.
func TestLiteralCalledInALoop(t *testing.T) {
	nudge := func() { runtime.Gosched() }
	for posted < 1 {
		nudge() // want `wait by a count of yields \(project_gosched_loop\)`
	}
}

func TestImmediatelyInvokedLiteral(t *testing.T) {
	for posted < 1 {
		func() { runtime.Gosched() }() // want `wait by a count of yields \(project_gosched_loop\)`
	}
}

func nudgeNamed() { runtime.Gosched() }

func TestNamedHelperInALoop(t *testing.T) {
	for posted < 1 {
		nudgeNamed() // want `wait by a count of yields \(project_gosched_loop\)`
	}
}

func TestMethodValueInALoop(t *testing.T) {
	yield := runtime.Gosched
	for posted < 1 {
		yield() // want `wait by a count of yields \(project_gosched_loop\)`
	}
}

// A backward goto is a loop with no for statement.
func TestGotoLoop(t *testing.T) {
again:
	runtime.Gosched() // want `wait by a count of yields \(project_gosched_loop\)`
	if posted < 1 {
		goto again
	}
}

func TestInAHelperLiteral(t *testing.T) {
	wait := func() {
		for posted < 1 {
			runtime.Gosched() // want `wait by a count of yields \(project_gosched_loop\)`
		}
	}
	wait()
}
