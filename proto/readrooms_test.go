package proto

import (
	"slices"
	"testing"
)

// The rooms a seat is delivered from are data, one list for each kind of seat, so the sync and the
// judge read the same answer (Plan 00024 Task 1.6): an ordinary seat reads the team's rooms, a
// mail account its one room, and the room seat mail-in and meta only, never main.
func TestReadPurposesNameTheRoomsEachKindOfSeatReads(t *testing.T) {
	for name, tc := range map[string]struct {
		kind string
		want []string
	}{
		"an ordinary seat":     {"", Purposes()},
		"the reader account":   {PurposeMailIn, []string{PurposeMailIn}},
		"the sender account":   {PurposeMailOut, []string{PurposeMailOut}},
		"the room seat":        {KindRoomSeat, []string{PurposeMailIn, PurposeMeta}},
		"a kind nobody knows":  {"mail-room", nil},
		"a kind with its case": {"Room-Seat", nil},
	} {
		if got := ReadPurposes(tc.kind); !slices.Equal(got, tc.want) {
			t.Errorf("%s: reads %v, want %v", name, got, tc.want)
		}
	}
}

// The room seat is delivered nothing from a room it does not read, whatever is posted there and
// whoever posts it: its judge never takes the event as a delivery or a fact. The shapes are every
// kind of post an agent, the coordinator, a human or the declared accounts can make, in every
// purpose outside the seat's read set.
func TestTheRoomSeatIsDeliveredNothingFromARoomItDoesNotRead(t *testing.T) {
	reads := ReadPurposes(KindRoomSeat)
	senders := map[string]string{
		"the coordinator":    coordID,
		"a worker":           workerID,
		"a human":            aliceID,
		"the admin":          adminID,
		"the reader account": workerID,
	}
	posts := map[string]func(to string) string{
		"a text":    func(to string) string { return textContent([]string{to}, "") },
		"a ping":    func(to string) string { return pingContent("review", []string{to}, "", "") },
		"a notice":  func(to string) string { return noticeContent(EventLeft, workerID, []string{to}) },
		"a mention": func(to string) string { return humanContent(mention(to)) },
	}
	for _, purpose := range AllPurposes() {
		if slices.Contains(reads, purpose) {
			continue
		}
		j := judge(t, roomSeatID, purpose)
		j.Roster = withComms(j.Roster)
		for sname, sender := range senders {
			for pname, post := range posts {
				v := j.Judge(mustParse(t, event(sender, 0, post(roomSeatID))))
				if v.Outcome == Deliver || v.Outcome == Fact {
					t.Errorf("%s by %s in %s: the room seat's verdict is %+v, want nothing delivered", pname, sname, purpose, v)
				}
			}
		}
	}
}
