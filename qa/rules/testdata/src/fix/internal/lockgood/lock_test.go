package lockgood

import (
	"os/exec"
	"sync"
	"testing"
	"time"

	"fix/internal/nowait"
	"fix/internal/pollhelp"
	"fix/internal/testwait"
	"fix/testkit/leakcheck"
)

// A helper of another package whose body does not wait is not a wait, whatever it is called.
func TestLockAcrossAHelperOfAnotherPackageThatDoesNotWait(t *testing.T) {
	var mu sync.Mutex
	ch := make(chan int, 1)
	mu.Lock()
	defer mu.Unlock()
	nowait.Note(ch, 1)
}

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

// A Lock and its Unlock in a nested block, with a wait after the block: the Unlock is in the Lock's
// own block, so the hold ends there and does not go on into the enclosing block.
func TestLockAndUnlockInANestedBlockThenAWait(t *testing.T) {
	var mu sync.Mutex
	ready := make(chan int)
	if len(ready) == 0 {
		mu.Lock()
		mu.Unlock()
	}
	<-ready
}

// A lock taken in a clause of a select: the select's own wait is over when the clause runs, and
// nothing waits after the lock.
func TestLockInASelectClauseAfterItsWait(t *testing.T) {
	var mu sync.Mutex
	events := make(chan int)
	select {
	case <-events:
		mu.Lock()
		defer mu.Unlock()
	case <-testwait.Done(t):
	}
}

// A lock taken in the body of an if whose header waited: the header ran before the body.
func TestLockInAnIfAfterAWaitInItsHeader(t *testing.T) {
	var mu sync.Mutex
	ready := make(chan int)
	if v := <-ready; v > 0 {
		mu.Lock()
		defer mu.Unlock()
	}
}

// DoneWithin returns the bounded channel and does not wait: the call under the lock is not a wait.
func TestLockAcrossACallThatOnlyReturnsAChannel(t *testing.T) {
	var mu sync.Mutex
	mu.Lock()
	defer mu.Unlock()
	over := testwait.DoneWithin(t, time.Second)
	_ = over
}

// A counter's Add raises it and returns: not a wait either.
func TestLockAcrossACounterAdd(t *testing.T) {
	var mu sync.Mutex
	c := testwait.NewCounter("event")
	mu.Lock()
	defer mu.Unlock()
	c.Add()
}

// A lock taken in a branch that returns while holding it: the code after the branch is not
// reached with the lock held.
func TestLockInABranchThatReturns(t *testing.T) {
	var mu sync.Mutex
	ready := make(chan int)
	if len(ready) > 0 {
		mu.Lock()
		defer mu.Unlock()
		return
	}
	<-ready
}

type world struct{ mu sync.Mutex }

func (w *world) lock()   { w.mu.Lock() }
func (w *world) unlock() { w.mu.Unlock() }

// A pair of helpers: one takes the lock and returns with it held, the other releases it, so the
// wait after the pair is made with nothing held.
func TestLockAndUnlockHelpersThenAWait(t *testing.T) {
	w := &world{}
	ready := make(chan int)
	w.lock()
	w.unlock()
	<-ready
}

// A lock in a file that is not a test file is not judged: see lockother.go in this package.
func TestAnotherWaitGroupUse(t *testing.T) {
	var wg sync.WaitGroup
	wg.Wait()
}

// The same calls with the lock released before them are no hold, and a method of the same name on
// a type of the test's own is no wait.
func TestCommandWaitAndSubtestRunAfterUnlock(t *testing.T) {
	var mu sync.Mutex
	cmd := exec.Command("true")
	mu.Lock()
	mu.Unlock()
	if err := cmd.Wait(); err != nil {
		t.Fatal(err)
	}
	t.Run("sub", func(t *testing.T) {})
}

func BenchmarkSubbenchmarkRunAfterUnlock(b *testing.B) {
	var mu sync.Mutex
	mu.Lock()
	mu.Unlock()
	b.Run("sub", func(b *testing.B) {})
}

type lookalike struct{}

func (lookalike) Wait() error { return nil }

func (lookalike) Run(string) {}

func TestLookalikeWaitAndRunUnderALock(t *testing.T) {
	var mu sync.Mutex
	var l lookalike
	mu.Lock()
	defer mu.Unlock()
	if err := l.Wait(); err != nil {
		t.Fatal(err)
	}
	l.Run("sub")
}

// A loop of bounded work with no sleep and no yield is no wait; the polls with the lock released
// first are no hold.
func TestLockAcrossBoundedWork(t *testing.T) {
	var mu sync.Mutex
	mu.Lock()
	defer mu.Unlock()
	if nowait.Sum(10) != 45 {
		t.Fatal("sum")
	}
}

func TestPollsAfterUnlock(t *testing.T) {
	var mu sync.Mutex
	mu.Lock()
	mu.Unlock()
	pollhelp.SleepUntil(func() bool { return true })
	pollhelp.YieldUntil(func() bool { return true })
	time.Sleep(time.Millisecond)
}
