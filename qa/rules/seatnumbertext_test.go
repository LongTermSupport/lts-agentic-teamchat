package rules

import (
	"path/filepath"
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

// An operator's text never has a person type or pick a seat number. The fixtures are each shape of
// it (a launch, a placeholder, a command naming the seat, a filled-in list, a choice's rows),
// built as a literal, a concatenation and a printf-style format, and the clean forms beside them
// (--seat next, a handle a command substitution supplies, a team, a diagnosis line); a test file
// and a package outside the operator trees complete the picture.
func TestSeatNumberText(t *testing.T) {
	root := filepath.Join(analysistest.TestData(), "seatnumbertext")
	analysistest.Run(t, root, SeatNumberText,
		"fix/internal/admin", "fix/cmd/teamchat-admin", "fix/internal/health", "other/outsideseat")
}
