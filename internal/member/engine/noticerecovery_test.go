package engine

import (
	"encoding/json"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// Plan 00024 Task 1.6: a mail notice is a message, so a send of it that was tried and not known to
// have landed is found again by recovery's ordinary read and paired by its transaction id. A notice
// put again for want of finding the first would be a second notice for one mail.

const noticeTxn = "tc00000000000000000000000000000001"

func triedNotice() state.Sending {
	return state.Sending{
		Txn: noticeTxn, Room: proto.PurposeMain, Kind: state.SendMailNotice, SinceMS: 1,
		Type: proto.MessageType, Content: json.RawMessage(`{"body":"mail waiting: new"}`),
	}
}

func messageWithTxn(txn string) json.RawMessage {
	return json.RawMessage(`{"event_id":"$n","type":"` + proto.MessageType + `","sender":"@a:x","origin_server_ts":9,` +
		`"unsigned":{"transaction_id":"` + txn + `"},"content":{"body":"mail waiting: new"}}`)
}

func TestATriedNoticeIsFoundAgainByItsTransactionId(t *testing.T) {
	tried := []state.Sending{triedNotice()}
	if got := matchTried([]json.RawMessage{messageWithTxn(noticeTxn)}, tried, "@a:x"); len(got) != 1 || got[0].id != "$n" {
		t.Fatalf("a tried notice and a message with its txn: %+v, want them paired", got)
	}
	if got := matchTried([]json.RawMessage{messageWithTxn("tc00000000000000000000000000000002")}, tried, "@a:x"); len(got) != 0 {
		t.Errorf("a tried notice was paired with a message of another txn: %+v", got)
	}
}
