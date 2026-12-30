package engine

import (
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/records"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// The room seat's intake counts the mail the seat still holds against its cap of pending mail
// (Plan 00024 Task 1.6): the view says how many pending rows are mail, and only those, however many
// other items wait, and a delivered mail (a ledger row) is seen by its id and is not pending.
func TestTheViewCountsPendingMailAlone(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	s := w.newStore(ops)
	s.Pending = []state.Pending{
		humanItem(ops, 1, 10, "").Pending,
		{ID: evID(2), Room: proto.PurposeMailIn, Item: records.KindMail, SentMS: 11, From: alice(ops)},
		{ID: evID(3), Room: proto.PurposeMailIn, Item: records.KindMail, SentMS: 12, From: alice(ops)},
	}
	s.Ledger = []state.Ledger{{ID: evID(4), Room: proto.PurposeMailIn, Item: records.KindMail, From: alice(ops), AtMS: 1}}
	w.add(ops, encodeStore(t, s))
	v, err := w.e.View(ops, []string{evID(2), evID(4), evID(9)}, nil, proto.Roster{})
	check(t, err)
	if v.MailPending != 2 {
		t.Errorf("the view counts %d pending mail rows, want 2", v.MailPending)
	}
	if !v.Seen(evID(2)) || !v.Seen(evID(4)) || v.Seen(evID(9)) {
		t.Errorf("SeenIDs = %+v, want the pending and the delivered mail and no other", v.SeenIDs)
	}
}
