package state

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// Plan 00013 Task 2.3: a restart request is tracked in the sent list as a row for the seat it
// names, and the host's receipt for it (done, refused with its reason, already-running) closes it.
func TestARestartRequestIsTrackedAndClosedByItsReceipt(t *testing.T) {
	s := sampleStore(t)
	s.AddRestart(eventID(30), otherID, 40)
	rows := s.SentOf(eventID(30))
	if len(rows) != 1 || !rows[0].Restart || rows[0].To != otherID || !rows[0].Open() {
		t.Fatalf("SentOf = %+v, want one open restart row for the seat", rows)
	}
	s.AddRestart(eventID(30), aliceID, 41)
	if n := len(s.SentOf(eventID(30))); n != 1 {
		t.Errorf("a request added again has %d rows, want 1", n)
	}
	steps := []struct {
		h       Heard
		changed bool
		state   string
	}{
		{Heard{Restart: true, Of: eventID(31), From: "@host:x", State: proto.RestartDone, AtMS: 50}, false, ""},
		{Heard{Restart: true, Of: eventID(30), From: "@host:x", State: "delivered", AtMS: 50}, false, ""},
		{Heard{Restart: true, Of: eventID(30), From: "@host:x", State: proto.RestartRefused, AtMS: 50}, false, ""},
		{Heard{Restart: true, Of: eventID(30), From: "@host:x", State: proto.RestartDone, Reason: "x", AtMS: 50}, false, ""},
		{Heard{Restart: true, Of: eventID(30), From: "@host:x", State: proto.RestartRefused, Reason: "Not Kebab", AtMS: 50}, false, ""},
		{Heard{Restart: true, Of: eventID(30), From: "@host:x", State: proto.RestartRefused, Reason: "rate-limited", AtMS: 50}, true, proto.RestartRefused},
		{Heard{Restart: true, Of: eventID(30), From: "@host:x", State: proto.RestartDone, AtMS: 49}, false, proto.RestartRefused},
		{Heard{Restart: true, Of: eventID(30), From: "@host:x", State: proto.RestartDone, AtMS: 60}, true, proto.RestartDone},
	}
	for i, st := range steps {
		if got := s.Hear(st.h); got != st.changed {
			t.Errorf("step %d: Hear(%+v) = %t, want %t", i, st.h, got, st.changed)
		}
		if got := s.SentOf(eventID(30))[0].State; got != st.state {
			t.Errorf("step %d: the row's state is %q, want %q", i, got, st.state)
		}
	}
	if s.SentOf(eventID(30))[0].Open() || len(s.OpenSent()) != 0 {
		t.Error("a restart row with a receipt is still open")
	}
	if _, err := s.encode(); err != nil {
		t.Fatalf("a store with a heard restart receipt does not encode: %v", err)
	}
}

// A member's ordinary receipt does not close a restart row, nor a restart receipt an ordinary
// row: the two are told apart by the row, whatever the receipt says.
func TestAnOrdinaryReceiptAndARestartReceiptStayApart(t *testing.T) {
	s := sampleStore(t)
	s.AddRestart(eventID(30), otherID, 40)
	s.AddSent(eventID(31), []string{otherID}, 41)
	if s.Hear(Heard{Of: eventID(30), From: otherID, State: proto.ReceiptDelivered, AtMS: 50}) {
		t.Error("an ordinary receipt closed a restart row")
	}
	if s.Hear(Heard{Restart: true, Of: eventID(31), From: "@host:x", State: proto.RestartDone, AtMS: 50}) {
		t.Error("a restart receipt closed an ordinary row")
	}
}

func TestARestartRowIsHeldWellFormed(t *testing.T) {
	cases := map[string]func(r *Sent){
		"a restart outcome on an ordinary row":     func(r *Sent) { r.Restart, r.State, r.StateMS = false, proto.RestartDone, 3 },
		"a receipt state on a restart row":         func(r *Sent) { r.State, r.StateMS = proto.ReceiptDelivered, 3 },
		"a refusal with no reason":                 func(r *Sent) { r.State, r.StateMS = proto.RestartRefused, 3 },
		"a done with a reason":                     func(r *Sent) { r.State, r.Reason, r.StateMS = proto.RestartDone, "rate-limited", 3 },
		"a refusal whose reason is not a name":     func(r *Sent) { r.State, r.Reason, r.StateMS = proto.RestartRefused, "Not Kebab", 3 },
	}
	for name, spoil := range cases {
		s := sampleStore(t)
		s.AddRestart(eventID(30), otherID, 40)
		spoil(&s.Sent[0])
		if _, err := s.encode(); err == nil || !strings.Contains(err.Error(), "a sent entry is not well formed") {
			t.Errorf("%s: encode = %v, want the sent entry refused", name, err)
		}
	}
}
