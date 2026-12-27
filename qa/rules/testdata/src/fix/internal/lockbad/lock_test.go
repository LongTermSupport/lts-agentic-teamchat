package lockbad

import (
	"sync"
	"testing"

	"fix/internal/testwait"
	"fix/testkit/leakcheck"
)

type recorder struct {
	mu   sync.Mutex
	seen []string
}

func (r *recorder) add(s string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.seen = append(r.seen, s)
}

// The defect, in the form of the hang this rule was written for: the test holds the lock for the
// rest of its body and waits, by a poll, for something the code under test does after it calls
// back into the test, and the callback needs the same lock.
func TestDeferredUnlockAcrossAPoll(t *testing.T) {
	var mu sync.Mutex
	logged := false
	mu.Lock() // want `lock held across a wait \(project_lock_across_wait\)`
	defer mu.Unlock()
	leakcheck.Poll(t, func() bool { return logged })
}

// The same lock, released later without a defer, with a receive between the two.
func TestLaterUnlockAcrossAReceive(t *testing.T) {
	var mu sync.Mutex
	ready := make(chan int)
	mu.Lock() // want `lock held across a wait \(project_lock_across_wait\)`
	<-ready
	mu.Unlock()
}

// A select is a wait, and a read lock is a lock.
func TestReadLockAcrossASelect(t *testing.T) {
	var mu sync.RWMutex
	events := make(chan int)
	mu.RLock() // want `lock held across a wait \(project_lock_across_wait\)`
	select {
	case <-events:
	case <-testwait.Done(t):
	}
	mu.RUnlock()
}

// A wait group's Wait is a wait.
func TestLockAcrossAGroupWait(t *testing.T) {
	var mu sync.Mutex
	var wg sync.WaitGroup
	mu.Lock() // want `lock held across a wait \(project_lock_across_wait\)`
	defer mu.Unlock()
	wg.Wait()
}

// A field's lock is a lock, and the wait is a bounded one, which still holds the lock for as long
// as it waits.
func TestFieldLockAcrossABoundedWait(t *testing.T) {
	r := &recorder{}
	r.mu.Lock() // want `lock held across a wait \(project_lock_across_wait\)`
	defer r.mu.Unlock()
	<-testwait.Done(t)
}

// acquire takes the recorder's lock and returns with it held.
func acquire(r *recorder) {
	r.mu.Lock()
}

// A lock taken in a helper before the wait is held across it: the call of the helper is the lock.
func TestLockTakenInAHelperBeforeTheWait(t *testing.T) {
	r := &recorder{}
	acquire(r) // want `lock held across a wait \(project_lock_across_wait\)`
	leakcheck.Poll(t, func() bool { return len(r.seen) > 0 })
	r.mu.Unlock()
}

// A function literal is its own function: the lock in its body is judged there.
func TestLockInAFunctionLiteral(t *testing.T) {
	var mu sync.Mutex
	done := make(chan int)
	check := func() {
		mu.Lock() // want `lock held across a wait \(project_lock_across_wait\)`
		defer mu.Unlock()
		<-done
	}
	check()
}
