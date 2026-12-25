package rules

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

// A test that waits by calling runtime.Gosched in a loop waits a count of yields, so the time it
// allows is a function of runner speed and the test fails on a slow host with nothing wrong (issue
// 201). The fixtures are the forms of that loop (a counted loop, a condition-only loop, a range
// over an int, nested loops, a loop inside a function literal, a yield through a local literal, a
// declared helper or the Gosched value, a backward goto, a dot import) and the clean forms beside
// them: a wait on a channel up to a bound, one yield outside any loop, a loop that does not yield,
// a literal that does not yield, a goroutine started in a loop, and a goto with no yield in its span.
func TestGoschedLoop(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), GoschedLoop, "fix/internal/yieldbad", "fix/internal/yielddot", "fix/internal/yieldgood")
}
