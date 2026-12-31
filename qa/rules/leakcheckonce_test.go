package rules

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

// A test that registers the leak check twice has the later check judge while what the earlier
// registration covers still runs (issue 176). The fixtures are the forms of a second
// registration (a helper reached in a loop, a helper called twice) and the clean forms beside
// them: one call, a call per subtest, a call in each of two branches.
func TestLeakCheckOnce(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), LeakCheckOnce, "fix/internal/oncebad", "fix/internal/oncegood")
}
