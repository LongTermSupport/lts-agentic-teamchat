package status

import (
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// The health view writes a membership for every room a team has, the two mail rooms of a team that
// declares the channel included (Plan 00024), so the record's check accepts the purpose of every
// room a team can have and refuses one that is no room's.
func TestARoomsRecordAcceptsEveryRoomATeamCanHave(t *testing.T) {
	for _, purpose := range proto.AllPurposes() {
		if err := checkRooms(map[string]string{purpose: memberships[0]}); err != nil {
			t.Errorf("a membership in %s is refused: %v", purpose, err)
		}
	}
	if err := checkRooms(map[string]string{"mail-sideways": memberships[0]}); err == nil {
		t.Error("a membership in a room that is no team's was accepted")
	}
}
