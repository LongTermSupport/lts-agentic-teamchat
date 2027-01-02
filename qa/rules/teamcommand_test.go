package rules

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

// A message that names a ccy-teams command the command does not have is flagged: an approval of a
// team, and a verb it has not; the commands it has, and a verb filled in, are not.
func TestTeamCommand(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), TeamCommand, "fix/teamcommand")
}
