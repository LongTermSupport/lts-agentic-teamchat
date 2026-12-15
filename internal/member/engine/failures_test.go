package engine

import (
	"strconv"
	"strings"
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

// A send warned for want of a receipt that is then bounced is one failure of one item and seat:
// the record kept is the first, never rewritten or doubled, through the writer's dedupe.
func TestABounceAfterANoReceiptWarningKeepsTheOneFirstRecord(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	w.sending(ops)
	id := posted(t, w.say(&ops, "hello", "repo.2"))
	at := w.sentOf(ops, id)[0].AtMS
	w.advanceTo(at + warnMS)
	w.until(func() bool { return len(w.e.teams[ops].delivery.noReceipt) == 1 })
	first := w.failuresOf(ops)
	if len(first) != 1 || first[0].Reason != failed.ReasonNoReceipt {
		t.Fatalf("records %+v, want the one no-receipt", first)
	}
	check(t, w.e.Heard(t.Context(), ops, []state.Heard{bouncedOf(ops, id, 2, at+warnMS+10)}))
	got := w.failuresOf(ops)
	if len(got) != 1 || got[0] != first[0] {
		t.Fatalf("records %+v after the bounce, want the first one unchanged", got)
	}
	w.restart()
	w.readd(ops)
	if got := w.failuresOf(ops); len(got) != 1 || got[0] != first[0] {
		t.Fatalf("records %+v after a restart, want the first one unchanged", got)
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

// The first change after a start sees the rows the store was loaded with as the prior: rows
// already bounced or already stamped warned yield no record, so a restart never records again.
func TestNoFailureRecordedForRowsAlreadyFailedWhenTheMemberStarts(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	s := w.newStore(ops)
	for n := 1; n <= 3; n++ {
		s.Sent = append(s.Sent, state.Sent{ID: evID(n), To: agent(ops, 2), AtMS: 10, State: proto.ReceiptBounced, Reason: proto.BounceReasons[0], StateMS: 20})
	}
	for n := 4; n <= 5; n++ {
		s.Sent = append(s.Sent, state.Sent{ID: evID(n), To: agent(ops, 3), AtMS: 10, WarnedMS: 30})
	}
	w.sendingWith(ops, s)
	check(t, w.e.ResetPosition(t.Context(), ops, 7))
	if got := w.failuresOf(ops); len(got) != 0 {
		t.Fatalf("a start recorded %d failures that were already stored: %+v", len(got), got)
	}
}

// The record is an add-on: a failures file of the member's that does not read cleanly never stops
// a store write. It is kept aside, named once in the log, and the new record is written.
func TestACorruptFailuresFileDoesNotStopTheStore(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	w.sending(ops)
	id := posted(t, w.say(&ops, "hello", "repo.2"))
	at := w.sentOf(ops, id)[0].AtMS
	seat := w.layout.Seat(ops)
	check(t, w.root.Replace(failed.Path(seat), []byte("hand-made garbage\n"), 0o600))
	check(t, w.e.Heard(t.Context(), ops, []state.Heard{bouncedOf(ops, id, 2, at+5)}))
	if got := w.sentOf(ops, id); len(got) != 1 || got[0].State != proto.ReceiptBounced {
		t.Fatalf("the store write did not happen: %+v", got)
	}
	got := w.failuresOf(ops)
	if len(got) != 1 || got[0].Item != id || got[0].Reason != failed.ReasonBounced {
		t.Fatalf("records %+v, want the new bounce", got)
	}
	kept, err := w.root.Read(seat.FailuresAside(w.clk.WallMS()), failed.MaxFile)
	check(t, err)
	if string(kept.Data) != "hand-made garbage\n" {
		t.Fatalf("the set-aside file holds %q", kept.Data)
	}
	if log := w.log.String(); strings.Count(log, "set aside") != 1 {
		t.Fatalf("the log names the set-aside %d times: %q", strings.Count(log, "set aside"), log)
	}
}

// A failures file that cannot be set aside costs the record, never the store write: the skip is
// named in the log with the running count of skipped records.
func TestAFailuresFileThatCannotBeSetAsideDoesNotStopTheStore(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	w.sending(ops)
	id := posted(t, w.say(&ops, "hello", "repo.2", "repo.3"))
	at := w.sentOf(ops, id)[0].AtMS
	seat := w.layout.Seat(ops)
	now := w.clk.WallMS()
	check(t, w.root.Replace(failed.Path(seat), []byte("hand-made garbage\n"), 0o600))
	check(t, w.root.Create(seat.FailuresAside(now), []byte("x"), 0o600))
	for n := 1; n <= 16; n++ {
		check(t, w.root.Create(seat.FailuresAside(now)+"-"+strconv.Itoa(n), []byte("x"), 0o600))
	}
	check(t, w.e.Heard(t.Context(), ops, []state.Heard{bouncedOf(ops, id, 2, at+5)}))
	check(t, w.e.Heard(t.Context(), ops, []state.Heard{bouncedOf(ops, id, 3, at+6)}))
	if got := w.sentOf(ops, id); len(got) != 2 || got[0].State != proto.ReceiptBounced || got[1].State != proto.ReceiptBounced {
		t.Fatalf("the store writes did not happen: %+v", got)
	}
	kept, err := w.root.Read(failed.Path(seat), failed.MaxFile)
	check(t, err)
	if string(kept.Data) != "hand-made garbage\n" {
		t.Fatalf("the file was touched: %q", kept.Data)
	}
	log := w.log.String()
	if strings.Count(log, "not set aside") != 2 || !strings.Contains(log, "skipped records so far: 1") || !strings.Contains(log, "skipped records so far: 2") {
		t.Fatalf("the log does not carry the running count of skips: %q", log)
	}
}
