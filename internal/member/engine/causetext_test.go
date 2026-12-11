package engine

import (
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/records"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// Issue 128: status and dropped show a cause as a person reads it beside the stored code.
func TestStatusAndDroppedShowTheCauseText(t *testing.T) {
	team := tid(t, "ops")
	rows := []state.Sent{{ID: evID(1), To: agent(team, 2), State: proto.ReceiptHeld, Reason: proto.ReasonUnresolved, Cause: proto.CauseNotFound}}
	recs := receiptRecords(team, rows, nil)
	got, ok := recs[0].(records.Receipt)
	if !ok || got.Cause == nil || *got.Cause != proto.CauseNotFound || got.CauseText == nil || *got.CauseText != "not found or no access" {
		t.Fatalf("receipt record %+v", recs[0])
	}
	plain := receiptRecords(team, []state.Sent{{ID: evID(2), To: agent(team, 2), State: proto.ReceiptDelivered}}, nil)
	if r, ok := plain[0].(records.Receipt); !ok || r.CauseText != nil {
		t.Fatalf("a receipt with no cause names a text: %+v", plain[0])
	}
	s := &state.Store{Dropped: []state.Dropped{{ID: evID(1), Room: proto.PurposeMain, From: agent(team, 2), Reason: proto.ReasonUnresolved, Cause: proto.CauseNoLogin}}}
	d, ok := droppedRecords(team, s, 0)[0].(records.Dropped)
	if !ok || d.Cause != proto.CauseNoLogin || d.CauseText != "no forge login" {
		t.Fatalf("dropped record %+v", d)
	}
}
