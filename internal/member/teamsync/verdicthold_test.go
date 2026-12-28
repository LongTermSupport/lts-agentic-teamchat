package teamsync

import (
	"errors"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
)

// handleHeldFor is how much fake time the team's judging slot is held by the test, the helper's
// longest hold of the handle (twelve looks of the verdict loop): the member's next sync is sent
// only after the slot is freed, so it arrives at the gate at about the twelfth look, and its
// request deadline comes in reach eight looks after that, beyond a fixed count of nineteen looks.
const handleHeldFor = handleHoldMax

// holdTheMembersHandle puts a token in the team's judging slot, which the member's handle of a
// sync answer takes first, and frees it once the fake clock has advanced d: until then the member
// has no next sync to send and no request in flight, so the looks of the verdict loop run on
// unpaced. A slot that is already taken fails the test by name.
func (w *world) holdTheMembersHandle(t *testing.T, d time.Duration) {
	t.Helper()
	slot := w.verdictTeam.judging
	select {
	case slot <- struct{}{}:
	default:
		t.Fatalf("the team's judging slot is already taken: the member's handle cannot be held")
	}
	w.clk.AfterFunc(d, func() {
		select {
		case <-slot:
		default:
		}
	})
}

// A held sync that the member sends late in the order of events, by the look the loop has reached,
// is still reached by the search for its deadline: the member's handle of the answer before it is
// held for twelve looks, so the next sync arrives at the gate only then, and its deadline comes in
// reach eight looks later. The helper's count of looks, which is nineteen, is not enough for that.
func TestAHeldSyncSentOnlyAfterTheTwelfthLookIsReached(t *testing.T) {
	w := newWorld(t)
	unreadable := func() (*state.Verdict, error) {
		return nil, errors.New("the verdict file could not be read")
	}
	w.startVerdictTeam(t, unreadable)
	g := w.holdTheNextSync()
	w.holdTheMembersHandle(t, handleHeldFor)
	w.lookToTheHeldDeadline(t, g)
	g.Open()
}
