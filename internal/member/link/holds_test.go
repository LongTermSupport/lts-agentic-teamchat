package link

import (
	"slices"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/engine"
)

// A hold is kept under its key until released, listed in key order, and a hold set again with
// the same text or a release of none changes nothing, so the engine is refreshed only when what
// it shows changed.
func TestHoldsAreKeptByKeyAndRefreshOnlyOnAChange(t *testing.T) {
	var h holds
	if h.refreshDue() {
		t.Fatal("a refresh is due with nothing held")
	}
	h.set("signal", engine.SeatHold{Cause: "a", Fix: "x"})
	h.set("membership", engine.SeatHold{Cause: "b", Fix: "y"})
	if !h.refreshDue() || h.refreshDue() {
		t.Fatal("a change is due once")
	}
	h.set("signal", engine.SeatHold{Cause: "a", Fix: "x"})
	h.release("render")
	if h.refreshDue() {
		t.Fatal("a refresh is due with nothing changed")
	}
	if got := h.list(); !slices.Equal(got, []engine.SeatHold{{Cause: "b", Fix: "y"}, {Cause: "a", Fix: "x"}}) {
		t.Fatalf("list %+v", got)
	}
	h.release("signal")
	if !h.refreshDue() || len(h.list()) != 1 {
		t.Fatalf("release: %+v", h.list())
	}
}
