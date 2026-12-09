package rules

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

// A role is asked of internal/roles, never branched on by proto's coordinator and worker
// constants, which sends a third role down the other branch (plan 00004, task 1.1). The fixtures
// are the comparisons, the switch cases and the defaulting assignments that name the constants,
// and the clean forms beside them: a role written into a value, returned or passed.
func TestRoleBranch(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), RoleBranch, "fix/internal/rolebranchbad", "fix/internal/rolebranchgood")
}
