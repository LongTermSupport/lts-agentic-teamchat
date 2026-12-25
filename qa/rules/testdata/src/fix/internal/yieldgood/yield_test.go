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

// A yield in a function literal that a loop only calls is the literal's own body, not a loop of
// its own.
func TestLiteralCalledInALoop(t *testing.T) {
	nudge := func() { runtime.Gosched() }
	for i := 0; i < 3; i++ {
		nudge()
	}
}
