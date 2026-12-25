package proto

import (
	"maps"
	"slices"
	"testing"
)

// No receipt is owed for anything in a mail room (Plan 00024 Task 1.6): mail the room seat drops or
// ignores, whoever posted it and whatever it holds, never owes a bounce to its sender, as nothing
// in reports or meta does, so a post in mail-in is never answered by a message in another room.
func TestNothingInAMailRoomOwesAReceipt(t *testing.T) {
	roster := withComms(testRoster(t))
	posters := append(slices.Sorted(maps.Keys(roster.Members)), aliceID, adminID)
	posts := map[string]string{
		"a plain text":       `{"msgtype":"m.text","body":"hello"}`,
		"a body with a mark": `{"msgtype":"m.text","body":"a\u202eb"}`,
		"a mention":          humanContent(mention(roomSeatID)),
		"a ping":             pingContent("review", []string{roomSeatID}, "", ""),
		"a typed key":        `{"msgtype":"m.text","body":"a","teamchat.mail_notice":{"kind":"x","event":"y"}}`,
		"an edit":            `{"msgtype":"m.text","body":"* a","m.new_content":{"msgtype":"m.text","body":"a"},"m.relates_to":{"rel_type":"m.replace","event_id":"$` + "e" + `"}}`,
	}
	for _, self := range []string{roomSeatID, roster.Comms.Reader, roster.Comms.Sender} {
		for _, purpose := range []string{PurposeMailIn, PurposeMailOut} {
			j := judge(t, self, purpose)
			j.Roster = roster
			for _, poster := range posters {
				for name, content := range posts {
					v := j.Judge(mustParse(t, event(poster, 0, content)))
					if reason, owed := j.Bounce(v); owed {
						t.Errorf("%s judging %s by %s in %s: a bounce for %q is owed (outcome %d)", self, name, poster, purpose, reason, v.Outcome)
					}
				}
			}
		}
	}
}
