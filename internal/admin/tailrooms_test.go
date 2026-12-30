package admin

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/carry"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// The carry tail is written over every room a team has, the two mail rooms of a team that declares
// the channel included (Plan 00024), so its check accepts an entry in each and refuses one in a
// room that is no team's.
func TestACarryTailAcceptsEveryRoomATeamCanHave(t *testing.T) {
	entry := func(room string) []carry.TailEntry {
		return []carry.TailEntry{{Room: room, EventID: "$" + strings.Repeat("a", 43), TsMS: 1_760_000_000_000}}
	}
	for _, purpose := range proto.AllPurposes() {
		if err := validTail(entry(purpose)); err != nil {
			t.Errorf("a tail entry in %s is refused: %v", purpose, err)
		}
	}
	if err := validTail(entry("mail-sideways")); err == nil {
		t.Error("a tail entry in a room that is no team's was accepted")
	}
}
