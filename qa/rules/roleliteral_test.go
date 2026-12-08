package rules

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

// A role is named by proto's constants, never by a string literal compared in place: a role named
// in two places drifts (plan 00003, task 0.3). The fixtures are the comparisons that name a role by
// its literal (==, !=, a switch case, either side) and the clean forms beside them: the constants,
// a literal that is no role, a literal that is only assigned or logged, and a test file.
func TestRoleLiteral(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), RoleLiteral, "fix/internal/rolebad", "fix/internal/rolegood")
}
