// Package testwait bounds what a test waits for. A wait that ends on t.Context().Done() ends only
// when the test does, so an event that never comes holds the test, and the package, to the
// package timeout, with a dump that names no assertion (issue 104). Done is the channel such a
// wait takes in its place: it closes at the test's end or when the budget has run out, whichever
// comes first, so the wait falls through to its own failure. The rule project_test_wait_unbounded
// refuses the unbounded form.
package testwait

import (
	"context"
	"testing"
	"time"
)

// Budget is how long one wait may last: far past the work of any test here, and past a loaded
// arm64 runner under the race detector.
const Budget = 5 * time.Minute

// Done is a channel that closes when the test ends or Budget has run out.
func Done(tb testing.TB) <-chan struct{} {
	tb.Helper()
	return DoneWithin(tb, Budget)
}

// Window delivers once d has passed. It is for a span that is meant to run out: how long a test
// watches for something that must not happen, or holds something back. A wait for something
// that must happen takes Done.
func Window(d time.Duration) <-chan time.Time {
	return time.After(d)
}

// DoneWithin is Done with a budget of d.
func DoneWithin(tb testing.TB, d time.Duration) <-chan struct{} {
	tb.Helper()
	ctx, cancel := context.WithTimeout(tb.Context(), d)
	tb.Cleanup(cancel)
	return ctx.Done()
}
