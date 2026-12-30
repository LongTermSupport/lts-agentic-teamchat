package state

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/records"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// mailRow is a pending mail row: the room seat's item for a mail the reader posted in mail-in.
func mailRow(n int) Pending {
	return Pending{ID: eventID(n), Room: proto.PurposeMailIn, Item: records.KindMail, SentMS: 11, From: otherID}
}

// A mail is a pending item and a ledger entry like any other, in the room mail-in: a store that
// holds both encodes, and the round trip changes nothing.
func TestAStoreHoldsMailInPendingAndLedgerRows(t *testing.T) {
	s := sampleStore(t)
	s.Pending = append(s.Pending, mailRow(40))
	s.AddLedger(LedgerOf(mailRow(41), 30))
	data, err := s.encode()
	if err != nil {
		t.Fatalf("a store with mail rows does not encode: %v", err)
	}
	got, err := DecodeStore(data)
	check(t, err)
	again, err := got.encode()
	check(t, err)
	if string(again) != string(data) {
		t.Fatalf("round trip changed the store:\n%s\n%s", data, again)
	}
}

// The room and the item belong together: mail is only ever in mail-in, and mail-in holds nothing
// but mail, in pending and in the ledger alike. Every other pairing is refused.
func TestMailAndTheMailInRoomAreNotSeparated(t *testing.T) {
	cases := map[string]Pending{
		"mail in main":        {ID: eventID(40), Room: proto.PurposeMain, Item: records.KindMail, SentMS: 11, From: otherID},
		"mail in meta":        {ID: eventID(40), Room: proto.PurposeMeta, Item: records.KindMail, SentMS: 11, From: otherID},
		"mail in mail-out":    {ID: eventID(40), Room: proto.PurposeMailOut, Item: records.KindMail, SentMS: 11, From: otherID},
		"a text in mail-in":   {ID: eventID(40), Room: proto.PurposeMailIn, Item: records.KindHuman, SentMS: 11, From: aliceID},
		"a peer in mail-in":   {ID: eventID(40), Room: proto.PurposeMailIn, Item: records.KindPeer, SentMS: 11, From: otherID},
		"a ping in mail-in":   {ID: eventID(40), Room: proto.PurposeMailIn, Item: records.KindPing, SentMS: 11, From: otherID, Verb: new("review")},
		"a notice in mail-in": {ID: eventID(40), Room: proto.PurposeMailIn, Item: records.KindNotice, SentMS: 11, From: otherID},
	}
	for name, p := range cases {
		s := sampleStore(t)
		s.Pending = append(s.Pending, p)
		if _, err := s.encode(); err == nil || !strings.Contains(err.Error(), "a pending entry is not well formed") {
			t.Errorf("%s as a pending row: encoded as %v, want refused", name, err)
		}
		l := sampleStore(t)
		l.AddLedger(LedgerOf(p, 30))
		if _, err := l.encode(); err == nil || !strings.Contains(err.Error(), "a ledger entry is not well formed") {
			t.Errorf("%s as a ledger row: encoded as %v, want refused", name, err)
		}
	}
}

// The floor of mail-in is derived at every start from the roster, never stored: a store naming a
// floor for the room is refused, and so is a drop or a receipt in it, which only the three
// human rooms have.
func TestTheMailInRoomHasNoFloorDropOrReceiptInTheStore(t *testing.T) {
	floor := sampleStore(t)
	floor.Sync.FloorMS[proto.PurposeMailIn] = 12
	if _, err := floor.encode(); err == nil {
		t.Error("a floor for mail-in was stored")
	}
	drop := sampleStore(t)
	drop.Dropped[0].Room = proto.PurposeMailIn
	if _, err := drop.encode(); err == nil {
		t.Error("a drop in mail-in was stored")
	}
	receipt := sampleStore(t)
	receipt.Receipts[0].Room = proto.PurposeMailIn
	if _, err := receipt.encode(); err == nil {
		t.Error("a receipt in mail-in was stored")
	}
}

// The room seat's unread mail is bounded: a store holds at most MaxMailPending pending mail rows
// and refuses one more, and the cap is a count of mail rows alone, so other items are not counted
// against it.
func TestAStoreHoldsAtMostMaxMailPendingMailRows(t *testing.T) {
	if MaxMailPending != 64 {
		t.Fatalf("MaxMailPending = %d, the ruled cap is 64", MaxMailPending)
	}
	s := sampleStore(t)
	for i := range MaxMailPending {
		s.Pending = append(s.Pending, mailRow(100+i))
	}
	if _, err := s.encode(); err != nil {
		t.Fatalf("%d pending mail rows (the cap) do not encode: %v", MaxMailPending, err)
	}
	s.Pending = append(s.Pending, mailRow(100+MaxMailPending))
	if _, err := s.encode(); err == nil || !strings.Contains(err.Error(), "pending holds more than") {
		t.Fatalf("%d pending mail rows encoded as %v, want the cap refused", MaxMailPending+1, err)
	}
}
