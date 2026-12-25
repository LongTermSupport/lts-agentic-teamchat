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
// never stops the goroutine it is called from, so any goroutine may call it.
func (c *Counter) Await(tb testing.TB, n int, bound time.Duration) bool {
	tb.Helper()
	timer := time.NewTimer(bound)
	defer timer.Stop()
	for {
		c.mu.Lock()
		reached, changed, seen := c.n >= n, c.changed, c.n
		c.mu.Unlock()
		if reached {
			return true
		}
		select {
		case <-changed:
		case <-timer.C:
			tb.Errorf("waited %v for %d of %s, saw %d", bound, n, c.what, seen)
			return false
		}
	}
}
