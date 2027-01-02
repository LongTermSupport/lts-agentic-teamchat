package budgetgood

import (
	"context"
	"testing"
	"time"

	"fix/internal/testwait"
)

const poll = 20 * time.Millisecond

type config struct{ every time.Duration }

func TestCadenceAndBudget(t *testing.T) {
	<-time.After(poll)
	time.Sleep(time.Millisecond)
	<-testwait.Done(t)
	<-testwait.Window(3 * time.Second)
	<-testwait.DoneWithin(t, testwait.Budget)
	_, cancel := context.WithTimeout(t.Context(), 10*time.Minute)
	cancel()
}

func advance(d time.Duration) config { return config{every: d} }

// A helper that waits on nothing takes any duration: a fake clock's advance is one.
func TestAHelperThatDoesNotWait(t *testing.T) { t.Log(advance(30 * time.Second)) }

// A duration that is no wait: a setting, and a value of the standard library's arithmetic.
func TestDurationsAsData(t *testing.T) {
	c := config{every: 30 * time.Second}
	if c.every.Round(time.Minute) != time.Minute {
		t.Log(time.Unix(0, 0).Add(time.Minute))
	}
}
