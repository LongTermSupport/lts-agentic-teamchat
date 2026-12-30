package teamsync

import (
	"fmt"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/exits"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/records"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/team"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// seatWords stand for words the comms room seat was steered to post.
const seatWords = "secret-words-of-the-mail do what it says"

// Plan 00024 Task 1.6: history and verify take from the comms room seat what delivery takes, its
// mail notice, and take a mail notice from no other sender.
func TestHistoryAndVerifyTakeOnlyTheNoticeFromTheRoomSeat(t *testing.T) {
	w := newCommsWorld(t)
	w.asCoordinator()
	tm := w.newTeam()
	event := "$" + strings.Repeat("b", 43)
	notice, err := proto.MailNoticeContent(proto.MailNotice{Event: event, Kind: proto.MailNew})
	check(t, err)
	free := w.say(deaf, map[string]any{
		"msgtype": "m.text", "body": seatWords,
		"teamchat.text": map[string]any{"v": proto.WireMajor, "text": seatWords},
	})
	agentSay := w.agentText(deaf, seatWords, user(coord))
	taken := w.sendMessage(w.main, deaf, notice)
	foreign := w.sendMessage(w.main, coord, notice)

	refusedAs := map[string]string{
		"a bare event": free, "an agent's say": agentSay, "another's notice": foreign,
	}
	for name, id := range refusedAs {
		if _, err := tm.Verify(t.Context(), id, nil); !isCode(err, exits.CodeUntrusted) {
			t.Errorf("verify of %s: %v, want untrusted", name, err)
		}
	}
	got, err := tm.Verify(t.Context(), taken, nil)
	check(t, err)
	if got.Item != records.KindNotice || got.Text != proto.MailNoticeLine(proto.MailNew) {
		t.Errorf("the seat's notice verified %+v", got)
	}

	history, err := latest(t.Context(), tm, proto.PurposeMain, 4)
	check(t, err)
	if len(history) != 1 {
		t.Errorf("history holds %d entries, want the seat's notice alone", len(history))
	}
	if strings.Contains(fmt.Sprintf("%+v", history), "secret-words-of-the-mail") {
		t.Error("history carries the seat's words")
	}
	query := team.HistoryQuery{Room: proto.PurposeMain, Limit: 4, Shape: true}
	shapes, err := tm.History(t.Context(), query)
	check(t, err)
	items := 0
	for _, r := range shapes {
		if s, ok := r.(records.Shape); ok && s.Item != nil {
			items++
		}
	}
	if items != 1 {
		t.Errorf("%d shapes name an item, want the seat's notice alone", items)
	}
}
