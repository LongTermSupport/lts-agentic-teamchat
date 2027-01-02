package testwait_test

import (
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/testwait"
)

// DoneWithin closes once its budget has run out, though the test is still running.
func TestDoneWithinClosesWhenTheBudgetRunsOut(t *testing.T) {
	done := testwait.DoneWithin(t, time.Millisecond)
	select {
	case <-done:
	case <-time.After(testwait.Budget):
		t.Fatal("the channel stayed open past its budget")
	}
}

// Window delivers once its span has run out, and not before.
func TestWindowDeliversAfterItsSpan(t *testing.T) {
	long := testwait.Window(time.Hour)
	select {
	case <-long:
		t.Fatal("the window ran out at once")
	default:
	}
	start := testwait.Window(time.Millisecond)
	select {
	case <-start:
	case <-testwait.Done(t):
		t.Fatal("the window never ran out")
	}
}

// Done is open while the test runs inside its budget: a wait on it is not cut short.
func TestDoneIsOpenInsideItsBudget(t *testing.T) {
	select {
	case <-testwait.Done(t):
		t.Fatal("the channel was closed at once")
	default:
	}
}

// The budget is the one every test of the module shares, and is far longer than a test's work.
func TestTheBudgetIsMinutes(t *testing.T) {
	if testwait.Budget < time.Minute {
		t.Fatalf("budget %s, want at least a minute", testwait.Budget)
	}
}
