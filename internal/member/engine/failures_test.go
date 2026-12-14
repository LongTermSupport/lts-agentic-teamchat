package engine

import (
	"testing"

	failed "github.com/LongTermSupport/lts-agentic-teamchat/internal/failures"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// failuresOf is the failed delivery records team id's member wrote, through the failures
// package, the one reader of the file.
func (w *world) failuresOf(id paths.TeamID) []failed.Record {
	w.t.Helper()
	recs, dropped, err := failed.Load(w.root, w.layout.Seat(id), id, w.clk.WallMS())
	check(w.t, err)
	if len(dropped) != 0 {
		w.t.Fatalf("the member wrote lines that do not read back: %v", dropped)
	}
	return recs
}

func bouncedOf(tm paths.TeamID, id string, n int, at int64) state.Heard {
	return state.Heard{Of: id, From: agent(tm, n), State: proto.ReceiptBounced, Reason: proto.BounceReasons[0], AtMS: at}
}

// A send that goes unanswered to the limit yields one no-receipt record, naming the addressee's
// seat ID and the send, and nothing else; the warning repeated or the member restarted adds none.
func TestFailureRecordedOnceForANoReceiptWarning(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	w.sending(ops)
	id := posted(t, w.say(&ops, "hello", "repo.2"))
	at := w.sentOf(ops, id)[0].AtMS
	if got := w.failuresOf(ops); len(got) != 0 {
		t.Fatalf("a record before any failure: %+v", got)
	}
	w.advanceTo(at + warnMS)
	w.until(func() bool { return len(w.e.teams[ops].delivery.noReceipt) == 1 })
	got := w.failuresOf(ops)
	if len(got) != 1 {
		t.Fatalf("records %+v, want one", got)
	}
	r := got[0]
	if r.V != 1 || r.Team != "ops" || r.Seat != "repo.2+site.podman" || r.Reason != failed.ReasonNoReceipt ||
		r.Item != id || r.AtMS < at+warnMS {
		t.Fatalf("record %+v", r)
	}
	w.advanceTo(at + 3*warnMS)
	w.restart()
	w.readd(ops)
	w.advanceTo(at + 5*warnMS)
	if got := w.failuresOf(ops); len(got) != 1 {
		t.Fatalf("a repeat or a restart wrote another record: %+v", got)
	}
}

// A bounced receipt yields one bounced record per addressee; a later receipt never rewrites or
// clears it, and a delivered one yields none.
func TestFailureRecordedOnceForABounce(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	w.sending(ops)
	id := posted(t, w.say(&ops, "hello", "repo.2", "repo.3"))
	at := w.sentOf(ops, id)[0].AtMS
	check(t, w.e.Heard(t.Context(), ops, []state.Heard{bouncedOf(ops, id, 2, at+5), heardOf(ops, id, 3, at+6)}))
	got := w.failuresOf(ops)
	if len(got) != 1 || got[0].Seat != "repo.2+site.podman" || got[0].Reason != failed.ReasonBounced || got[0].Item != id {
		t.Fatalf("records %+v, want the one bounce", got)
	}
	first := got[0]
	check(t, w.e.Heard(t.Context(), ops, []state.Heard{heardOf(ops, id, 2, at+50)}))
	if got := w.failuresOf(ops); len(got) != 1 || got[0] != first {
		t.Fatalf("a later receipt rewrote the record: %+v", got)
	}
}

// A restart request is no delivery to a seat: neither its warning nor its outcome is a failure.
func TestNoFailureRecordedForAPlainDeliveredSend(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	w.sending(ops)
	id := posted(t, w.say(&ops, "hello", "repo.2"))
	at := w.sentOf(ops, id)[0].AtMS
	check(t, w.e.Heard(t.Context(), ops, []state.Heard{heardOf(ops, id, 2, at+5)}))
	w.advanceTo(at + 3*warnMS)
	if got := w.failuresOf(ops); len(got) != 0 {
		t.Fatalf("records for a delivered send: %+v", got)
	}
}
