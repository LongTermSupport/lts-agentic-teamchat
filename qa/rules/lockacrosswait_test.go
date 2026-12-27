package rules

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

// A test that holds a lock across a wait for something the code under test does after it calls
// back into the test, where the callback needs the same lock, waits for ever: a deadlock between
// the waiter and the thing it waits for, with no clock in it (Plan 00035, the mail-in room test).
// The fixtures are the forms of the hold (a deferred unlock, an unlock later without a defer, a
// read lock, a field's lock, a lock taken in a helper that returns with it held, a lock in a
// function literal) across each form of wait (a poll, a receive, a select, a wait group's Wait, a
// bounded receive), and the clean forms beside them: the wait first and the lock after, a lock
// released before the wait, a held span with no wait in it, a wait in a goroutine started while
// the lock is held, a helper that releases its own lock, and a file that is not a test file. A
// wait made by a call of a function of the package, one or two calls down, is a wait, and an
// embedded mutex and a sync.Locker are locks; a hold is read in source order, so a lock and a wait
// on different branches are flagged (pinned, a known false positive). What the rule does not see
// is pinned too, in lockblind: a wait in a function of another package, and an unlock on one
// branch only, with or without an early return, so a count is a lower bound.
func TestLockAcrossWait(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), LockAcrossWait,
		"fix/internal/lockbad", "fix/internal/lockgood", "fix/internal/lockblind")
}
