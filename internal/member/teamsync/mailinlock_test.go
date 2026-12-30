package teamsync

import (
	"errors"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/testkit/leakcheck"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/team"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// Plan 00024 Task 1.6: mail is read only by a seat its launcher locked. A room seat that is not
// locked never tries mail-in, so no word from outside reaches it, and the log says why.
func TestAnUnlockedRoomSeatNeverReadsMailIn(t *testing.T) {
	w := newCommsWorld(t)
	w.asRoomSeat()
	w.writeMirror()
	// What the world set up itself is not the seat reading.
	mark := len(w.srv.Requests())
	tm := w.newTeam(func(c *Config) { c.RoomSeatLocked = false })
	w.startTeam(tm)
	waitMetaJoined(t, tm)
	leakcheck.Poll(t, func() bool { return strings.Contains(w.log.String(), "mail-in is not read") })
	if calls := w.mailInCalls(mark); len(calls) != 0 {
		t.Errorf("requests naming mail-in: %q", calls)
	}
	// A mail item a locked run left pending is not fetched again either.
	// It stays pending, for a locked run to take.
	event := "$" + strings.Repeat("a", 43)
	if _, err := tm.Refetch(t.Context(), proto.PurposeMailIn, event); err == nil || errors.Is(err, team.ErrItemGone) {
		t.Errorf("the refetch of a pending mail: %v", err)
	}
	// Nor does the notice's check fetch from mail-in.
	if _, err := tm.Notices().GetEvent(t.Context(), w.ids.MailIn, event); err == nil {
		t.Error("an unlocked seat fetched from mail-in for a notice")
	}
	if calls := w.mailInCalls(mark); len(calls) != 0 {
		t.Errorf("requests naming mail-in after the refetch: %q", calls)
	}
	if got := tm.MailInRoom().State; got == team.ReportsJoined {
		t.Errorf("mail-in is %v", got)
	}
}
