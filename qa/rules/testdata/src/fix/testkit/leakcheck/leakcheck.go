// Package leakcheck is the fixture's stand-in for the kit's leakcheck: its Poll is a yield loop,
// as the kit's is, with no receive in it.
package leakcheck

import (
	"runtime"
	"testing"
)

// Poll stands in for the kit's Poll: it yields until the condition holds.
func Poll(tb testing.TB, cond func() bool) {
	tb.Helper()
	for !cond() {
		runtime.Gosched()
	}
}
