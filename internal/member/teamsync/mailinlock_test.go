package teamsync

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/testkit/leakcheck"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/team"
)

// Plan 00024 Task 1.6: mail is read only by a seat its launcher locked. A room seat that is not
// locked never tries mail-in, so no word from outside reaches it, and the log says why.
func TestAnUnlockedRoomSeatNeverReadsMailIn(t *testing.T) {
	w := newCommsWorld(t)
	w.asRoomSeat()
	w.writeMirror()
	tm := w.newTeam(func(c *Config) { c.RoomSeatLocked = false })
	w.startTeam(tm)
	waitMetaJoined(t, tm)
	leakcheck.Poll(t, func() bool { return strings.Contains(w.log.String(), "mail-in is not read") })
	if calls := w.mailInCalls(0); len(calls) != 0 {
		t.Errorf("requests naming mail-in: %q", calls)
	}
	if got := tm.MailInRoom().State; got == team.ReportsJoined {
		t.Errorf("mail-in is %v", got)
	}
}
