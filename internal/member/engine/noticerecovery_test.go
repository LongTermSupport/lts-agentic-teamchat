package engine

import (
	"context"
	"encoding/json"
	"slices"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/matrix"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// Plan 00024 Task 1.6: the mail notice is its own event type, so a send of it that was tried and not
// known to have landed is found again by a read that asks for that type, and is paired with an event
// of that type only. A notice read as a message, or a message as a notice, is a different send; a
// notice put again for want of finding the first would be a second notice for one mail.

const noticeTxn = "tc00000000000000000000000000000001"

func triedNotice() state.Sending {
	return state.Sending{
		Txn: noticeTxn, Room: proto.PurposeMain, Kind: state.SendMailNotice, SinceMS: 1,
		Type: proto.MailNoticeType, Content: json.RawMessage(`{"body":"mail waiting: new"}`),
	}
}

type typesSeen struct {
	pagedNotices

	types [][]string
}

func (p *typesSeen) Messages(ctx context.Context, room string, req matrix.MessagesRequest) (matrix.MessagesPage, error) {
	p.types = append(p.types, req.Types)
	return p.pagedNotices.Messages(ctx, room, req)
}

func TestRecoveryReadAsksForTheNoticeTypeToo(t *testing.T) {
	n := &typesSeen{}
	if _, err := ownSince(t.Context(), n, "!main", ownRead{self: "@a:x"}); err != nil {
		t.Fatal(err)
	}
	if len(n.types) == 0 || !slices.Contains(n.types[0], proto.MailNoticeType) || !slices.Contains(n.types[0], proto.MessageType) {
		t.Errorf("the recovery read asked for types %v, want the message and the notice", n.types)
	}
}

func eventOfType(typ, txn string) json.RawMessage {
	return json.RawMessage(`{"event_id":"$n","type":"` + typ + `","sender":"@a:x","origin_server_ts":9,` +
		`"unsigned":{"transaction_id":"` + txn + `"},"content":{"body":"mail waiting: new"}}`)
}

func TestATriedNoticeIsPairedWithAnEventOfItsOwnTypeOnly(t *testing.T) {
	tried := []state.Sending{triedNotice()}
	if got := matchTried([]json.RawMessage{eventOfType(proto.MailNoticeType, noticeTxn)}, tried, "@a:x"); len(got) != 1 || got[0].id != "$n" {
		t.Fatalf("a tried notice and an event of the notice's type with its txn: %+v, want them paired", got)
	}
	if got := matchTried([]json.RawMessage{eventOfType(proto.MessageType, noticeTxn)}, tried, "@a:x"); len(got) != 0 {
		t.Errorf("a tried notice was paired with a message of its txn: %+v", got)
	}
	text := tried[0]
	text.Kind, text.Type = state.SendText, proto.MessageType
	if got := matchTried([]json.RawMessage{eventOfType(proto.MailNoticeType, noticeTxn)}, []state.Sending{text}, "@a:x"); len(got) != 0 {
		t.Errorf("a tried message was paired with a notice of its txn: %+v", got)
	}
}
