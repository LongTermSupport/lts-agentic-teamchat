package lockgood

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

// A short method of a fake: it locks, reads or appends, and waits for nothing.
func (r *recorder) add(s string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.seen = append(r.seen, s)
}

func (r *recorder) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.seen)
}

// The fixed form of the hang: wait first, take the lock only to read what was seen.
func TestWaitThenLock(t *testing.T) {
	r := &recorder{}
	leakcheck.Poll(t, func() bool { return r.count() > 0 })
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.seen) == 0 {
		t.Fatal("nothing seen")
	}
}

// The lock is released before the wait.
func TestUnlockedBeforeTheWait(t *testing.T) {
	var mu sync.Mutex
	ready := make(chan int)
	mu.Lock()
	mu.Unlock()
	<-ready
}

// A lock and its release with no wait between them, then a wait.
func TestLockedSpanWithNoWait(t *testing.T) {
	var mu sync.Mutex
	n := 0
	mu.Lock()
	n++
	mu.Unlock()
	<-testwait.Done(t)
	_ = n
}

// A wait in a function literal that is started, not called, while the lock is held: the literal
// runs on its own, and the lock is released before the test waits.
func TestWaitInAStartedLiteral(t *testing.T) {
	var mu sync.Mutex
	done := make(chan int)
	mu.Lock()
	go func() { <-done }()
	mu.Unlock()
}

// A helper that takes and releases the lock itself returns with nothing held.
func lockedRead(r *recorder) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.seen)
}

func TestHelperThatReleases(t *testing.T) {
	r := &recorder{}
	_ = lockedRead(r)
	leakcheck.Poll(t, func() bool { return r.count() > 0 })
}

// The lock and the wait are on different branches and are never held together: the Lock's own
// block ends before the wait.
func TestLockAndWaitOnDifferentBranches(t *testing.T) {
	var mu sync.Mutex
	ready := make(chan int)
	locked := len(ready) == 0
	if locked {
		mu.Lock()
		mu.Unlock()
	} else {
		<-ready
	}
}

// A lock in a file that is not a test file is not judged: see lockother.go in this package.
func TestAnotherWaitGroupUse(t *testing.T) {
	var wg sync.WaitGroup
	wg.Wait()
}
