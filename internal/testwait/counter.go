package testwait

import (
	"sync"
	"testing"
	"time"
)

// Counter is a counted signal: the code under test, or a fake it calls, raises it with Add each
// time the event happens, and a test waits for the count with Await. The wait blocks on a channel
// that Add closes, so how long it takes is how long the event takes, and a count of scheduler
// yields (the rule project_gosched_loop refuses) is never the bound.
type Counter struct {
	what    string
	mu      sync.Mutex
	n       int
	changed chan struct{}
}

// NewCounter returns a counter at zero; what names the event for the failure a wait reports.
func NewCounter(what string) *Counter {
	return &Counter{what: what, changed: make(chan struct{})}
}

// Add raises the count by one and wakes every wait. It is safe from any goroutine.
func (c *Counter) Add() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.n++
	close(c.changed)
	c.changed = make(chan struct{})
}

// Count is the count now.
func (c *Counter) Count() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.n
}

// Await waits until the count is at least n, for at most bound. It reports a wait that ran out
// with Errorf, naming the event, the count it wanted and the count it saw, and returns false; it
// never stops the goroutine it is called from, so any goroutine may call it while the test is
// running (a report after the test has ended is a fault of the testing package).
func (c *Counter) Await(tb testing.TB, n int, bound time.Duration) bool {
	tb.Helper()
	if c.Within(n, bound) {
		return true
	}
	tb.Errorf("waited %v for %d of %s, saw %d", bound, n, c.what, c.Count())
	return false
}

// Within waits until the count is at least n, for at most d, and says whether it got there. It
// reports nothing: a test that gives an event a slice of time before it does something else (move
// a fake clock on) asks it, and keeps the failure for the wait that has a real bound.
func (c *Counter) Within(n int, d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()
	for {
		c.mu.Lock()
		reached, changed := c.n >= n, c.changed
		c.mu.Unlock()
		if reached {
			return true
		}
		select {
		case <-changed:
		case <-timer.C:
			// An Add and the timer may be ready together and select takes either: the count is read
			// once more, so a wait whose count was reached is never reported as one that ran out.
			return c.Count() >= n
		}
	}
}
