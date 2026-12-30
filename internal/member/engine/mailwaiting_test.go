package engine

import (
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/team"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

func waitingBatch(n int) team.Batch {
	var b team.Batch
	for i := 0; i < n; i++ {
		id := "$" + strings.Repeat("a", 41) + string(rune('a'+i/26)) + string(rune('a'+i%26))
		b.MailWaiting = append(b.MailWaiting, proto.MailWaiting{Kind: proto.MailNew, Event: id})
	}
	return b
}

// Mail waiting is a trailing fact held in memory: it makes a delivery of facts alone due, at most the
// cap of it goes in one delivery, and a delivery takes out only what it told, so the rest follows in a
// later one and none is lost.
func TestMailWaitingIsHeldDeliveredInCapsAndTakenOutOnlyWhenTold(t *testing.T) {
	d := &deliveryState{}
	d.hold(waitingBatch(proto.MaxTrailingLines+3), nil)
	if _, due := d.factsAt("", false); !due {
		t.Fatal("held mail waiting does not make a delivery of facts due")
	}
	first := d.take("", namer{}, nil, nil)
	if got := len(first.facts.MailWaiting); got != proto.MaxTrailingLines {
		t.Fatalf("a delivery carries %d lines, want the cap %d", got, proto.MaxTrailingLines)
	}
	d.sent(first, true, time.Second)
	second := d.take("", namer{}, nil, nil)
	if got := len(second.facts.MailWaiting); got != 3 {
		t.Fatalf("the next delivery carries %d lines, want the 3 left", got)
	}
	d.sent(second, true, 2*time.Second)
	if _, due := d.factsAt("", false); due {
		t.Error("told mail waiting is still due")
	}
}

// A fact that cannot render never holds the team's deliveries.
func TestMailWaitingIsForgottenWhenFactsAreDropped(t *testing.T) {
	d := &deliveryState{}
	d.hold(waitingBatch(2), nil)
	d.drop("")
	if len(d.mailWaiting) != 0 {
		t.Errorf("%d held after a drop", len(d.mailWaiting))
	}
}
