package rules

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

// A test's wait with a budget of seconds fails on a loaded runner although the code is right
// (issue 135). The fixtures are the forms of such a budget (a timer, a sleep, a context, a
// testwait channel, and a constant handed to a test's own helper) and the clean forms beside
// them: testwait.Done, a poll's sub-second cadence, a budget no shorter than testwait.Budget,
// and a duration that is data, not a wait.
func TestTestWaitShort(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), TestWaitShort, "fix/internal/budgetbad", "fix/internal/budgetgood")
}
