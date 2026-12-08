package waitgood

import (
	"testing"
	"time"

	"fix/internal/testwait"
)

// The bounded channel is the wait's way out.
func TestBounded(t *testing.T) {
	events := make(chan int)
	select {
	case <-events:
	case <-testwait.Done(t):
		t.Fatal("no event")
	}
}

// A select with a timer arm is bounded by it, whatever else it receives.
func TestTimerArm(t *testing.T) {
	events := make(chan int)
	select {
	case <-events:
	case <-time.After(time.Second):
		t.Fatal("no event")
	case <-t.Context().Done():
	}
}

// The context handed on, never waited on at its end, is no wait.
func TestContextHandedOn(t *testing.T) {
	ctx := t.Context()
	if ctx.Err() != nil {
		t.Fatal("ended")
	}
	use(t.Context())
}

func use(any) {}
