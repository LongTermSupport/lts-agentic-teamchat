package engine

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// A message the ledger lists as refused since the team was taken up is named in one delivery
// (issue 41), and once: not one refused before, and not one the sender withdrew.
func TestADeliveryNamesAMessageNotGivenOnce(t *testing.T) {
	dw := newDeliveryWorld(t, state.DeliverySocket)
	a := tid(t, "alpha")
	s := dw.newStore(a)
	drop := func(n int, at int64, reason string) state.Dropped {
		return state.Dropped{ID: evID(n), Room: heldPending(a).Room, From: agent(a, 2), SentMS: at, AtMS: at, Reason: reason}
	}
	s.Dropped = []state.Dropped{
		drop(1, startWall-1, proto.ReasonStale),
		drop(2, startWall, proto.ReasonStale),
		drop(3, startWall, proto.ReasonRedacted),
	}
	f := dw.add(a, encodeStore(t, s))
	<-f.running
	f.notices.set(roster(a))
	dw.facts(false)

	ev := dw.next()
	if want := "\nnot given: '" + evID(2) + "' from repo.2+site.podman was not delivered to you (stale)"; !strings.Contains(ev.text, want) {
		t.Fatalf("the delivery: %q\nwant the line %q", ev.text, want)
	}
	if n := strings.Count(ev.text, "\nnot given: "); n != 1 {
		t.Fatalf("%d lines, want the one refusal since the team was taken up: %q", n, ev.text)
	}
	dw.clk.Advance(2 * trailingEvery)
	dw.settle()
	if n := dw.dial.dialCount(); n != 1 {
		t.Fatalf("%d deliveries, want the message named once", n)
	}
}
