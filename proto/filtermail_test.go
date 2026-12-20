package proto

import (
	"bytes"
	"testing"
)

// The room seat syncs mail-in beside main, which it still reads for the roster; no other seat's
// filter names a mail room (the reader and the sender post there and read their one room by the
// requests their own tool makes, not by sync), whatever the questions room's readiness.
func TestOnlyTheRoomSeatSyncsMailIn(t *testing.T) {
	r := withComms(testRoster(t))
	for name, form := range map[string]func(Roster, Anchors, bool) Value{"sync": SyncFilter, "re-add": SyncFilterReAdd} {
		for _, ready := range []bool{true, false} {
			seat := form(r, anchors(roomSeatID), ready).Compact()
			if !bytes.Contains(seat, []byte(r.Rooms.MailIn)) || !bytes.Contains(seat, []byte(mainRoom)) {
				t.Errorf("%s, ready %v: the room seat's filter lacks mail-in or main:\n%s", name, ready, seat)
			}
			if bytes.Contains(seat, []byte(r.Rooms.MailOut)) {
				t.Errorf("%s, ready %v: the room seat's filter names mail-out:\n%s", name, ready, seat)
			}
			for who, self := range map[string]string{
				"the reader": r.Comms.Reader, "the sender": r.Comms.Sender, "the coordinator": coordID, "an ordinary worker": lxcWorkerID,
			} {
				if got := form(r, anchors(self), ready).Compact(); bytes.Contains(got, []byte(r.Rooms.MailIn)) || bytes.Contains(got, []byte(r.Rooms.MailOut)) {
					t.Errorf("%s, ready %v: %s syncs a mail room:\n%s", name, ready, who, got)
				}
			}
		}
	}
}

// A team that declares no comms has the filters it always had: the same bytes with and without
// the mail rooms in its roster, since a mail room is no member's to sync until a room seat is
// named.
func TestATeamWithNoCommsKeepsItsFilters(t *testing.T) {
	plain := testRoster(t)
	rooms := withMailRooms(plain)
	for _, self := range []string{workerID, coordID} {
		if a, b := SyncFilter(plain, anchors(self), true).Compact(), SyncFilter(rooms, anchors(self), true).Compact(); !bytes.Equal(a, b) {
			t.Errorf("%s: a roster that has mail rooms but no comms changed the filter:\n%s\n%s", self, a, b)
		}
	}
}
