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

func TestInAHelperLiteral(t *testing.T) {
	wait := func() {
		for posted < 1 {
			runtime.Gosched() // want `wait by a count of yields \(project_gosched_loop\)`
		}
	}
	wait()
}
