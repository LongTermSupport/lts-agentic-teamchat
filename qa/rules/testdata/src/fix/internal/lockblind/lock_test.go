package lockblind

import (
	"sync"
	"testing"

	"fix/internal/waithelp"
)

// What the rule does not see, pinned: each function holds a lock across a wait and none is
// reported, so a count by the rule is a lower bound. A later rule that sees one of them fails this
// fixture, and its wants are written then.

// A wait made by a function of another package: the rule follows calls to the functions of the
// package it is judging only.
func TestLockAcrossAWaitInAnotherPackage(t *testing.T) {
	var mu sync.Mutex
	ready := make(chan int)
	mu.Lock()
	defer mu.Unlock()
	waithelp.WaitFor(ready)
}

// The lock is released on one branch only, and the wait comes after the branch: the hold is read
// to the first Unlock in source order, which ends it before the wait although the lock is still
// held when the branch is not taken.
func TestUnlockOnOneBranchOnly(t *testing.T) {
	var mu sync.Mutex
	ready := make(chan int)
	skip := len(ready) == 0
	mu.Lock()
	if skip {
		mu.Unlock()
	}
	<-ready
}

// The same with an early return on the branch that unlocks.
func TestUnlockBeforeAnEarlyReturn(t *testing.T) {
	var mu sync.Mutex
	ready := make(chan int)
	mu.Lock()
	if len(ready) > 0 {
		mu.Unlock()
		return
	}
	<-ready
	mu.Unlock()
}
