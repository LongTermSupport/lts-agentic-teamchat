package proto_test

import (
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// Plan 00024 Task 1.6: of the agents' events in main, the mail notice is what is taken from the
// comms room seat and from no other sender, and a team with no channel has no such seat.
func TestTakesFromAgent(t *testing.T) {
	const seat, other = "@seat:host.example", "@other:host.example"
	declared := proto.Roster{Comms: proto.Comms{RoomSeat: seat}}
	for _, c := range []struct {
		name, sender, key string
		roster            proto.Roster
		want              bool
	}{
		{"the seat's notice", seat, proto.KeyMailNotice, declared, true},
		{"the seat's say", seat, proto.KeyText, declared, false},
		{"another's say", other, proto.KeyText, declared, true},
		{"another's notice", other, proto.KeyMailNotice, declared, false},
		{"a say with no channel", other, proto.KeyText, proto.Roster{}, true},
		{"a notice with no channel", other, proto.KeyMailNotice, proto.Roster{}, false},
	} {
		if got := c.roster.TakesFromAgent(c.sender, c.key); got != c.want {
			t.Errorf("%s: taken %t, want %t", c.name, got, c.want)
		}
	}
}
