package oncebad

import (
	"testing"

	"fix/testkit/leakcheck"
)

func newWorld(t *testing.T) {
	t.Helper()
	leakcheck.Check(t)
}

func deliver(t *testing.T) { newWorld(t) }

func TestLoop(t *testing.T) {
	for range 2 {
		deliver(t) // want `leak check registered again`
	}
}

func TestTwice(t *testing.T) {
	newWorld(t)
	newWorld(t) // want `leak check registered again`
}
