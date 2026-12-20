package proto

import (
	"slices"
	"testing"
)

// A mail room's delivery rule is Task 1.6's open design (the event's format, its floor and its
// records), so until it exists an event there is a fault for the seat that reads the room, never an
// ordinary main item: the judge fails closed, and lifting the room seat's hold needs that rule and
// its tests, which replace this one.
func TestAnEventInAMailRoomIsAFaultNotAMainItemUntilItsRuleExists(t *testing.T) {
	roster := withComms(testRoster(t))
	for name, tc := range map[string]struct{ self, purpose string }{
		"the room seat in mail-in":   {roster.Comms.RoomSeat, PurposeMailIn},
		"the reader in mail-in":      {roster.Comms.Reader, PurposeMailIn},
		"the sender in mail-out":     {roster.Comms.Sender, PurposeMailOut},
		"the coordinator in mail-in": {coordID, PurposeMailIn},
	} {
		j := judge(t, tc.self, tc.purpose)
		j.Roster = roster
		for pname, poster := range map[string]string{"the reader": roster.Comms.Reader, "a human": aliceID, "the coordinator": coordID} {
			if poster == tc.self {
				continue
			}
			v := j.Judge(mustParse(t, event(poster, 0, textContent([]string{tc.self}, ""))))
			if v.Outcome == Deliver || v.Outcome == Fact {
				t.Errorf("%s, a text by %s: %+v, want nothing delivered", name, pname, v)
			}
			if kind := roster.Comms.KindOf(tc.self); slices.Contains(ReadPurposes(kind), tc.purpose) && v.Outcome != Fault {
				t.Errorf("%s, a text by %s: %+v, want a fault, as no rule reads that room yet", name, pname, v)
			}
		}
	}
}
