package oncegood

import (
	"testing"

	"fix/testkit/leakcheck"
)

func newWorld(t *testing.T) {
	t.Helper()
	leakcheck.Check(t)
}

func TestOne(t *testing.T) { newWorld(t) }

func TestPerSubtest(t *testing.T) {
	for _, name := range []string{"a", "b"} {
		t.Run(name, func(t *testing.T) { newWorld(t) })
	}
}

func TestEitherBranch(t *testing.T) {
	if testing.Short() {
		newWorld(t)
	} else {
		newWorld(t)
	}
}
