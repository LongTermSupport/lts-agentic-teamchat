package traffic

import (
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// The traffic verb reads every room a team has, the two mail rooms of a team that declares the
// channel (Plan 00024) among them, so its answer's own check accepts a room of every purpose a team
// can have: traffic in the mail rooms is counted like any other, since it is load on the
// homeserver. A room that is no team's is still refused.
func TestACountsAnswerAcceptsEveryRoomATeamCanHave(t *testing.T) {
	w := window(t)
	for _, purpose := range proto.AllPurposes() {
		c := Counts{
			Window: w, Rooms: []RoomRead{{Room: purpose, Events: 1, Pages: 1}},
			Rows: []Row{{Key: Key{Room: purpose, HourMS: h1, Type: "m.room.message"}, Count: 1}},
		}
		if err := c.Validate(); err != nil {
			t.Errorf("a count of %s is refused: %v", purpose, err)
		}
	}
	side := Counts{Window: w, Rooms: []RoomRead{{Room: "mail-sideways", Events: 0, Pages: 1}}}
	if err := side.Validate(); err == nil {
		t.Error("a count of a room that is no team's was accepted")
	}
}
