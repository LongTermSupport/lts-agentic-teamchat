package proto

import (
	"slices"
	"testing"
)

// A mail room no rule reads is a fault for a seat that reads it, never an ordinary main item: the
// judge fails closed. The room seat's reading of mail-in has its own rule (mailin_test.go), so the
// cases here are the rooms and seats with none: the reader account in mail-in, the sender account
// in mail-out, and a seat that does not read the room.
func TestAnEventInAMailRoomIsAFaultNotAMainItemUntilItsRuleExists(t *testing.T) {
	roster := withComms(testRoster(t))
	for name, tc := range map[string]struct{ self, purpose string }{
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
