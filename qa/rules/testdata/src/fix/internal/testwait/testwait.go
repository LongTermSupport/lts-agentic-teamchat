// Package testwait is the fixture's stand-in for internal/testwait.
package testwait

import "testing"

// Done stands in for the bounded channel.
func Done(tb testing.TB) <-chan struct{} {
	tb.Helper()
	return nil
}
