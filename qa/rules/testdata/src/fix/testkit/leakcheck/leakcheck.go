// Package leakcheck is the fixture's stand-in for the kit's leakcheck: a wait by polling a
// condition, with no bound of its own.
package leakcheck

import (
	"testing"
	"time"
)

// Poll stands in for the kit's Poll: it waits for the condition by sleeping between looks.
func Poll(tb testing.TB, cond func() bool) {
	tb.Helper()
	for !cond() {
		<-time.After(time.Millisecond)
	}
}
