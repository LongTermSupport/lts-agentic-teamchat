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
// wait made by a call of a function whose body waits, of this package or of another (an analysis
// fact, read from the body), is a wait, and an embedded mutex and a sync.Locker are locks; a hold
// ends only at an Unlock of the same lock in the Lock's block or an enclosing block, and goes on
// into the enclosing block when its own block ends with none (not when it ends in a return), and
// a deferred Unlock holds to the end of the function, so an unlock on one branch, in a loop or in
// a switch case does not end the hold. The rule's holes are false positives on purpose, since the
// fix (wait first, lock after) is always right: a lock and a wait on different branches, with the
// unlock in a later block, are pinned as one. What the rule does not see is pinned in lockblind:
// a send, a lock held into the next iteration of a loop, a wait through a function value or an
// interface method, so a count is a lower bound of the holds. The rule flags the hold, not the
// deadlock: an instance is not a hang that was seen.
func TestLockAcrossWait(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), LockAcrossWait,
		"fix/internal/lockbad", "fix/internal/lockgood", "fix/internal/lockblind")
}
