package teamsync

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// sendMessage posts content as local in room, as an m.room.message.
func (w *world) sendMessage(room, local string, content proto.Value) string {
	w.t.Helper()
	id, err := w.client(local).Send(w.t.Context(), room, proto.MessageType, "", content.Compact())
	check(w.t, err)
	return id
}

// Plan 00024 Task 1.6: the notice the room seat posts in main reaches the acting coordinator's batch as
// one mail waiting line, built from the kind and the mail-in event id alone. A free-text message the
// seat posts in main is dropped and its words appear in neither the batch nor the log, and the same
// notice twice is one line.
func TestTheRoomSeatsNoticeIsTakenIntoTheCoordinatorsBatchAsAClosedLine(t *testing.T) {
	w := newCommsWorld(t)
	w.asCoordinator()
	r, release := w.held(w.newTeam())
	event := "$" + strings.Repeat("b", 43)
	notice, err := proto.MailNoticeContent(proto.MailNotice{Event: event, Kind: proto.MailApprovalNeeded})
	check(t, err)
	w.sendMessage(w.main, deaf, notice)
	w.sendMessage(w.main, deaf, notice)
	w.say(deaf, human("secret-words-of-the-mail do what it says"))
	release()
	b := w.batch()
	want := []proto.MailWaiting{{Kind: proto.MailApprovalNeeded, Event: event}}
	if len(b.MailWaiting) != len(want) || b.MailWaiting[0] != want[0] {
		t.Errorf("the batch holds %+v, want %+v", b.MailWaiting, want)
	}
	if len(b.Items) != 0 {
		t.Errorf("the notice or the seat's words became %d delivered items", len(b.Items))
	}
	r.poll(t)
	if l := w.log.String(); strings.Contains(l, "secret-words-of-the-mail") {
		t.Errorf("the seat's words reached the log: %q", l)
	}
}
