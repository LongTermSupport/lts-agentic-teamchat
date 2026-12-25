package yieldgood

import (
	"runtime"
	"testing"
	"time"
)

// A wait on the event the code under test signals, up to a real bound, is no count of yields.
func TestWaitOnAChannel(t *testing.T) {
	posted := make(chan struct{}, 1)
	go func() { posted <- struct{}{} }()
	select {
	case <-posted:
	case <-time.After(time.Minute):
		t.Fatal("no request")
	}
}

// One yield outside any loop is a nudge, not a wait.
func TestOneYield(t *testing.T) {
	runtime.Gosched()
}

// A loop that does not yield is not the class.
func TestLoopWithoutAYield(t *testing.T) {
	n := 0
	for i := 0; i < 3; i++ {
		n += i
	}
	if n != 3 {
		t.Fatal(n)
	}
}

// A literal that does not yield, called in a loop, is no wait by yields.
func TestLiteralWithoutAYieldInALoop(t *testing.T) {
	n := 0
	add := func() { n++ }
	for i := 0; i < 3; i++ {
		add()
	}
}

// A goroutine started in a loop that yields once is a nudge to that goroutine, not a wait.
func TestGoroutineThatYieldsStartedInALoop(t *testing.T) {
	for i := 0; i < 3; i++ {
		go func() { runtime.Gosched() }()
	}
}

// A backward goto with no yield between its label and itself is no wait by yields.
func TestGotoWithoutAYield(t *testing.T) {
	n := 0
again:
	n++
	if n < 3 {
		goto again
	}
	runtime.Gosched()
}
