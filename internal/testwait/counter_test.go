package testwait

import (
	"strings"
	"sync"
	"testing"
	"time"
)

// recorder is a testing.TB that keeps what a failed wait reports instead of failing the test.
type recorder struct {
	testing.TB
	mu   sync.Mutex
	errs []string
}

func (r *recorder) Helper() {}

func (r *recorder) Errorf(format string, args ...any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.errs = append(r.errs, format)
}

func (r *recorder) reported() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.errs...)
}

func TestAwaitReturnsAtOnceWhenTheCountIsAlreadyReached(t *testing.T) {
	c := NewCounter("announce posts")
	c.Add()
	c.Add()
	if !c.Await(t, 2, time.Minute) {
		t.Fatal("a count already at 2 must satisfy a wait for 2")
	}
}

func TestAwaitIsReleasedByAnAddFromAnotherGoroutine(t *testing.T) {
	c := NewCounter("announce posts")
	go func() {
		time.Sleep(10 * time.Millisecond)
		c.Add()
	}()
	if !c.Await(t, 1, time.Minute) {
		t.Fatal("an Add from another goroutine must release the wait")
	}
}

func TestAwaitFailsByNameWhenTheBoundPasses(t *testing.T) {
	c := NewCounter("announce posts")
	c.Add()
	r := &recorder{TB: t}
	if c.Await(r, 3, 20*time.Millisecond) {
		t.Fatal("a count of 1 must not satisfy a wait for 3")
	}
	got := r.reported()
	if len(got) != 1 || !strings.Contains(got[0], "%s") {
		t.Fatalf("a timed out wait must report once, by Errorf, got %v", got)
	}
}

func TestWithinIsQuietWhenTheCountIsNotReached(t *testing.T) {
	c := NewCounter("announce posts")
	if c.Within(1, 10*time.Millisecond) {
		t.Fatal("nothing was added, so the count of 1 is not reached")
	}
	c.Add()
	if !c.Within(1, time.Minute) {
		t.Fatal("a count of 1 must satisfy a wait for 1")
	}
}

func TestAwaitMayBeCalledFromAnyGoroutine(t *testing.T) {
	c := NewCounter("announce posts")
	done := make(chan bool, 1)
	go func() { done <- c.Await(t, 1, time.Minute) }()
	c.Add()
	select {
	case ok := <-done:
		if !ok {
			t.Fatal("the wait must be satisfied")
		}
	case <-time.After(time.Minute):
		t.Fatal("the wait never returned")
	}
}
