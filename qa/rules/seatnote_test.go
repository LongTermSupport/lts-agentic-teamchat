package rules

import (
	"path/filepath"
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

// A seat's note is free text, and a message may be pasted from into a shell: no message repeats
// it. The fixtures are the ways it reaches one (a format argument, a quoting call, a
// concatenation) and the clean forms beside them (a test of it, and the note stored as data).
func TestSeatNoteInText(t *testing.T) {
	root := filepath.Join(analysistest.TestData(), "seatnote")
	analysistest.Run(t, root, SeatNoteInText, "fix/internal/apply")
}
