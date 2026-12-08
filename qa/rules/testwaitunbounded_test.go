package rules

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

// A wait that ends on t.Context().Done() ends only with the test, so an event that never comes holds
// the package to its timeout (issue 104). The fixtures are the forms of that wait (a select arm, a
// bare receive, a receive through the testing.TB interface) and the clean forms beside them:
// testwait.Done, a select with a timer arm, and a use of the context that is no wait on its end.
func TestTestWaitUnbounded(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), TestWaitUnbounded, "fix/internal/waitbad", "fix/internal/waitgood")
}
