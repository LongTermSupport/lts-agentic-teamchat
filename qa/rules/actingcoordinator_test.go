package rules

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

// The roster file's acting coordinator is written by one function (plan 00002, task 1.4), so a
// second assigner cannot give a team two coordinators or undo a standby's takeover. The fixtures
// are the allowed writers (internal/apply's assignActing and decoder, all of internal/restore), the
// second assigner and the writes from elsewhere, and the reads that are not writes.
func TestActingCoordinatorWrite(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), ActingCoordinatorWrite,
		"fix/internal/apply", "fix/internal/restore", "fix/internal/actingbad")
}
