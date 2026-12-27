package lockblind

import (
	"sync"
	"testing"

	"fix/internal/waithelp"
)

// What the rule does not see, pinned: the function holds a lock across a wait and nothing is
// reported, so a count by the rule is a lower bound. A later rule that sees it fails this fixture,
// and its want is written then.

// A wait made through a function value: the callee is not known by name, so the call is not
// followed.
func TestLockAcrossAWaitThroughAFunctionValue(t *testing.T) {
	var mu sync.Mutex
	ready := make(chan int)
	wait := waithelp.WaitFor
	mu.Lock()
	defer mu.Unlock()
	wait(ready)
}

type waiter interface{ Wait(ch chan int) }

// A wait made through an interface method: the dynamic callee is not known.
func TestLockAcrossAWaitThroughAnInterface(t *testing.T) {
	var mu sync.Mutex
	var w waiter
	ready := make(chan int)
	mu.Lock()
	defer mu.Unlock()
	if w != nil {
		w.Wait(ready)
	}
}

// A send is not judged: whether it waits depends on the channel's capacity, which the rule does
// not know.
func TestLockAcrossASend(t *testing.T) {
	var mu sync.Mutex
	ch := make(chan int)
	mu.Lock()
	defer mu.Unlock()
	ch <- 1
}

// A lock taken in a loop's body and never released holds into the next iteration's wait, which the
// rule does not follow: the hold ends at the end of the body.
func TestLockHeldIntoTheNextIteration(t *testing.T) {
	var mu sync.Mutex
	ch := make(chan int)
	for i := 0; i < 3; i++ {
		<-ch
		mu.Lock()
		_ = i
	}
}
