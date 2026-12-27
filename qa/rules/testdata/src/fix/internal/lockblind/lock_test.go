package lockblind

import (
	"sync"
	"testing"

	"fix/internal/waithelp"
)

// What the rule does not see, pinned: the function holds a lock across a wait and nothing is
// reported, so a count by the rule is a lower bound. A later rule that sees it fails this fixture,
// and its want is written then.

// A wait made by a function of another package: the rule follows calls to the functions of the
// package it is judging only.
func TestLockAcrossAWaitInAnotherPackage(t *testing.T) {
	var mu sync.Mutex
	ready := make(chan int)
	mu.Lock()
	defer mu.Unlock()
	waithelp.WaitFor(ready)
}
