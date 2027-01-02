// Package testwait is the fixture's stand-in for internal/testwait.
package testwait

import (
	"testing"
	"time"
)

// Budget stands in for the longest a wait may last.
const Budget = 5 * time.Minute

// Done stands in for the bounded channel.
func Done(tb testing.TB) <-chan struct{} {
	tb.Helper()
	return nil
}

// Window stands in for the span that is meant to run out.
func Window(d time.Duration) <-chan time.Time {
	_ = d
	return nil
}

// DoneWithin stands in for the channel bounded by d: the call returns at once, the caller waits.
func DoneWithin(tb testing.TB, d time.Duration) <-chan struct{} {
	tb.Helper()
	_ = d
	return nil
}

// Counter stands in for the counted signal: Add raises it and returns, Await and Within block.
type Counter struct{ n int }

// NewCounter returns a counter at zero.
func NewCounter(what string) *Counter {
	_ = what
	return &Counter{}
}

// Add raises the count and returns.
func (c *Counter) Add() { c.n++ }

// Await blocks until the count is at least n, for at most bound.
func (c *Counter) Await(tb testing.TB, n int, bound time.Duration) bool {
	tb.Helper()
	return c.Within(n, bound)
}

// Within blocks until the count is at least n, for at most d.
func (c *Counter) Within(n int, d time.Duration) bool {
	if c.n >= n {
		return true
	}
	<-time.After(d)
	return c.n >= n
}
