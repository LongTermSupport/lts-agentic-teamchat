package lockbad

import (
	"os/exec"
	"sync"
	"testing"
	"time"

	"fix/internal/pollhelp"
	"fix/internal/testwait"
	"fix/internal/waithelp"
	"fix/testkit/leakcheck"
)

// A wait made by a function of another package, known by what its body does (an analysis fact),
// not by a name.
func TestLockAcrossAWaitInAnotherPackage(t *testing.T) {
	var mu sync.Mutex
	ready := make(chan int)
	mu.Lock() // want `lock held across a wait \(project_lock_across_wait\)`
	defer mu.Unlock()
	waithelp.WaitFor(ready)
}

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

// A counter's Await blocks: it is a wait by the body of the call, not by a channel the caller
// reads.
func TestLockAcrossACounterWait(t *testing.T) {
	var mu sync.Mutex
	c := testwait.NewCounter("event")
	mu.Lock() // want `lock held across a wait \(project_lock_across_wait\)`
	defer mu.Unlock()
	c.Await(t, 1, time.Second)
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

// waitReady waits for the channel; it is the wait of the next tests, one call down.
func waitReady(ch chan int) {
	<-ch
}

// waitViaHelper waits by calling waitReady: two calls down.
func waitViaHelper(ch chan int) {
	waitReady(ch)
}

// The same hang spelled with a helper: a lock held across a call of a function of this package
// whose body waits, one call down.
func TestLockAcrossAHelperThatWaits(t *testing.T) {
	var mu sync.Mutex
	ready := make(chan int)
	mu.Lock() // want `lock held across a wait \(project_lock_across_wait\)`
	defer mu.Unlock()
	waitReady(ready)
}

// And two calls down.
func TestLockAcrossAHelperOfAHelperThatWaits(t *testing.T) {
	var mu sync.Mutex
	ready := make(chan int)
	mu.Lock() // want `lock held across a wait \(project_lock_across_wait\)`
	defer mu.Unlock()
	waitViaHelper(ready)
}

type guarded struct {
	sync.Mutex
	n int
}

// An embedded mutex is a lock: the call is of the promoted method.
func TestEmbeddedMutexAcrossAWait(t *testing.T) {
	g := &guarded{}
	ready := make(chan int)
	g.Lock() // want `lock held across a wait \(project_lock_across_wait\)`
	defer g.Unlock()
	<-ready
}

// A lock held through the sync.Locker interface is a lock.
func TestLockerAcrossAWait(t *testing.T) {
	var l sync.Locker = &sync.Mutex{}
	ready := make(chan int)
	l.Lock() // want `lock held across a wait \(project_lock_across_wait\)`
	defer l.Unlock()
	<-ready
}

// A hold is read by block: it ends only at an Unlock of the same lock in the Lock's own block or in
// an enclosing block; when the Lock's block ends with none, the hold goes on into the enclosing
// block, to the function's end or to such an Unlock, and a deferred Unlock holds to the function's
// end. An Unlock inside a nested block does not end the hold of the outer block, since on the path
// where that block is not taken the lock is still held: the wait after it is a hold across a wait.
// The rule errs towards a false positive, since the fix (wait first, lock after) is always right.
func TestUnlockOnOneBranchOnly(t *testing.T) {
	var mu sync.Mutex
	ready := make(chan int)
	skip := len(ready) == 0
	mu.Lock() // want `lock held across a wait \(project_lock_across_wait\)`
	if skip {
		mu.Unlock()
	}
	<-ready
}

// The same with an early return on the branch that unlocks.
func TestUnlockBeforeAnEarlyReturn(t *testing.T) {
	var mu sync.Mutex
	ready := make(chan int)
	mu.Lock() // want `lock held across a wait \(project_lock_across_wait\)`
	if len(ready) > 0 {
		mu.Unlock()
		return
	}
	<-ready
	mu.Unlock()
}

// An Unlock in a loop's body is in a nested block too.
func TestUnlockInALoopBody(t *testing.T) {
	var mu sync.Mutex
	ready := make(chan int)
	mu.Lock() // want `lock held across a wait \(project_lock_across_wait\)`
	for range 3 {
		mu.Unlock()
		mu.Lock()
	}
	<-ready
	mu.Unlock()
}

// A lock taken in a branch and unlocked outside it, with a wait between: on the path where the
// branch is taken the lock is held across the wait, so the hold goes on into the enclosing block.
func TestLockTakenInABranchAndUnlockedOutsideIt(t *testing.T) {
	var mu sync.Mutex
	ready := make(chan int)
	if len(ready) == 0 {
		mu.Lock() // want `lock held across a wait \(project_lock_across_wait\)`
	}
	<-ready
	mu.Unlock()
}

// A pinned false positive, chosen on purpose: the lock and the wait are on different branches and
// are never held together, but the lock is unlocked in a later block, so the hold goes on past the
// wait. The fix (wait first, lock after) is always right, so the rule does not follow the paths.
func TestLockAndWaitOnDifferentBranches(t *testing.T) {
	var mu sync.Mutex
	ready := make(chan int)
	locked := len(ready) == 0
	if locked {
		mu.Lock() // want `lock held across a wait \(project_lock_across_wait\)`
	} else {
		<-ready
	}
	if locked {
		mu.Unlock()
	}
}

// And an Unlock in a switch case.
func TestUnlockInASwitchCase(t *testing.T) {
	var mu sync.Mutex
	ready := make(chan int)
	mu.Lock() // want `lock held across a wait \(project_lock_across_wait\)`
	switch len(ready) {
	case 0:
		mu.Unlock()
	}
	<-ready
}

func receiveOne(ch chan int) int { return <-ch }

func viaOne(ch chan int) int { return receiveOne(ch) }

func viaTwo(ch chan int) int { return viaOne(ch) }

func viaThree(ch chan int) int { return viaTwo(ch) }

// A wait three calls down: a pass that follows two levels does not see it, a fixed point does.
func TestLockAcrossAWaitThreeCallsDown(t *testing.T) {
	var mu sync.Mutex
	ready := make(chan int)
	mu.Lock() // want `lock held across a wait \(project_lock_across_wait\)`
	defer mu.Unlock()
	viaThree(ready)
}

// The standard library's waits known by name, the one list: a command's Wait and a test's or a
// benchmark's Run.
func TestLockAcrossACommandWait(t *testing.T) {
	var mu sync.Mutex
	cmd := exec.Command("true")
	mu.Lock() // want `lock held across a wait \(project_lock_across_wait\)`
	defer mu.Unlock()
	if err := cmd.Wait(); err != nil {
		t.Fatal(err)
	}
}

func TestLockAcrossASubtestRun(t *testing.T) {
	var mu sync.Mutex
	mu.Lock() // want `lock held across a wait \(project_lock_across_wait\)`
	defer mu.Unlock()
	t.Run("sub", func(t *testing.T) {})
}

func BenchmarkLockAcrossASubbenchmarkRun(b *testing.B) {
	var mu sync.Mutex
	mu.Lock() // want `lock held across a wait \(project_lock_across_wait\)`
	defer mu.Unlock()
	b.Run("sub", func(b *testing.B) {})
}

// A polling loop is a wait by what its body does: a for loop that sleeps or yields until a
// condition holds, here in another package, and a sleep itself.
func TestLockAcrossASleepPoll(t *testing.T) {
	var mu sync.Mutex
	mu.Lock() // want `lock held across a wait \(project_lock_across_wait\)`
	defer mu.Unlock()
	pollhelp.SleepUntil(func() bool { return true })
}

func TestLockAcrossAYieldPoll(t *testing.T) {
	var mu sync.Mutex
	mu.Lock() // want `lock held across a wait \(project_lock_across_wait\)`
	defer mu.Unlock()
	pollhelp.YieldUntil(func() bool { return true })
}

func TestLockAcrossASleep(t *testing.T) {
	var mu sync.Mutex
	mu.Lock() // want `lock held across a wait \(project_lock_across_wait\)`
	defer mu.Unlock()
	time.Sleep(time.Millisecond)
}
