package teamsync

import (
	"testing"
	"time"
)

// The wait for an announce ends before the watchdog of the world does, so a post that never comes
// fails the test by name and not the package at its watchdog. This pins the two constants; what
// the wait does when it runs out is read from the code.
func TestTheAnnounceWaitEndsBeforeTheWatchdog(t *testing.T) {
	var within, budget time.Duration = announceWithin, testBudget
	if within >= budget {
		t.Errorf("the announce wait is %v and the watchdog is armed at %v: the wait must end first", within, budget)
	}
	if within <= 0 {
		t.Errorf("the announce wait is %v, want a positive bound", within)
	}
}
