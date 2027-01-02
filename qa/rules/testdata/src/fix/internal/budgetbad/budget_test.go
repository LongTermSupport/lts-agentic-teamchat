package budgetbad

import (
	"context"
	"testing"
	"time"

	"fix/internal/testwait"
)

const settle = 30 * time.Second

func within(t *testing.T, limit time.Duration) {
	t.Helper()
	<-time.NewTimer(limit).C
}

// outer reaches the wait through within.
func outer(t *testing.T, d time.Duration) { within(t, d) }

func TestTimers(t *testing.T) {
	<-time.After(settle)                 // want `short wait budget \(project_test_wait_short\)`
	<-time.NewTimer(2 * time.Minute).C   // want `short wait budget`
	time.Sleep(time.Second)              // want `short wait budget`
	time.AfterFunc(5*time.Second, nil)   // want `short wait budget`
	<-testwait.DoneWithin(t, time.Minute) // want `short wait budget`
}

func TestCounter(t *testing.T) {
	c := testwait.NewCounter("event")
	c.Add()
	c.Await(t, 1, settle)  // want `short wait budget`
	c.Within(1, time.Second) // want `short wait budget`
}

func TestContexts(t *testing.T) {
	_, cancel := context.WithTimeout(t.Context(), settle) // want `short wait budget`
	cancel()
	_, cancel = context.WithTimeoutCause(t.Context(), settle, nil) // want `short wait budget`
	cancel()
}

func TestHandedToAHelper(t *testing.T) {
	within(t, settle) // want `short wait budget`
	outer(t, settle)  // want `short wait budget`
}
