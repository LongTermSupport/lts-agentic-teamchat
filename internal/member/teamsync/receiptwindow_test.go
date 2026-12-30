package teamsync

import (
	"slices"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// The time a send is asked about from is the local clock's, stamped after the post answered, and
// a receipt's is the server's (issue 83): a receipt posted before the send was recorded, or by a
// server whose clock is behind, is still read, by the one read and by the loop's tick.
func TestAReceiptStampedBeforeTheSendWasRecordedIsRead(t *testing.T) {
	w := newWorld(t)
	tm, _ := w.owedTeam(newFakeReceipts())
	waitMetaJoined(t, tm)
	of := w.agentText(me, "hello", user(peer))
	w.clk.Advance(time.Second)
	held := proto.Receipt{Of: of, To: []string{user(me)}, State: proto.ReceiptHeld, Reason: proto.ReasonAbsent, At: w.clk.WallMS()}
	w.postReceipt(peer, held)
	recorded := w.clk.WallMS() + 1
	want := state.Heard{Of: of, From: user(peer), State: held.State, Reason: held.Reason, AtMS: held.At}

	got, err := tm.ReadReceipts(t.Context(), recorded)
	check(t, err)
	if !slices.Contains(got, want) {
		t.Errorf("ReadReceipts from after the receipt = %+v, want %+v", got, want)
	}
	got, _, err = tm.readReceiptsOn(t.Context(), recorded)
	check(t, err)
	if !slices.Contains(got, want) {
		t.Errorf("a tick from after the receipt = %+v, want %+v", got, want)
	}
}
