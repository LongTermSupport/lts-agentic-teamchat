package proto

import (
	"bytes"
	"testing"
)

// The room seat syncs mail-in beside main, which it still reads for the roster, but only once it has
// joined the room and the room's state verified: until then its filter is the ordinary one, so an
// answer never carries mail-in events the seat has not yet the right to believe (the sync position
// moves on, and an event read before that is lost). No other seat's filter names a mail room, whatever
// is passed (the reader and the sender post there and read their one room by the requests their own
// tool makes, not by sync), or the questions room's readiness.
func TestOnlyAReadyRoomSeatSyncsMailIn(t *testing.T) {
	r := withComms(testRoster(t))
	forms := map[string]func(Roster, Anchors, bool, bool) Value{"sync": SyncFilterMail, "re-add": SyncFilterReAddMail}
	for name, form := range forms {
		for _, ready := range []bool{true, false} {
			plain := form(r, anchors(roomSeatID), ready, false).Compact()
			if bytes.Contains(plain, []byte(r.Rooms.MailIn)) {
				t.Errorf("%s, ready %v: a room seat that has not verified mail-in syncs it:\n%s", name, ready, plain)
			}
			seat := form(r, anchors(roomSeatID), ready, true).Compact()
			if !bytes.Contains(seat, []byte(r.Rooms.MailIn)) || !bytes.Contains(seat, []byte(mainRoom)) {
				t.Errorf("%s, ready %v: the room seat's filter lacks mail-in or main:\n%s", name, ready, seat)
			}
			if bytes.Contains(seat, []byte(r.Rooms.MailOut)) {
				t.Errorf("%s, ready %v: the room seat's filter names mail-out:\n%s", name, ready, seat)
			}
			noOtherSeatSyncsMail(t, r, name, form, ready)
		}
	}
}

// noOtherSeatSyncsMail checks that no seat but the room seat has a mail room in its filter, whatever
// the mail flag and readiness say.
func noOtherSeatSyncsMail(t *testing.T, r Roster, name string, form func(Roster, Anchors, bool, bool) Value, ready bool) {
	t.Helper()
	for who, self := range map[string]string{
		"the reader": r.Comms.Reader, "the sender": r.Comms.Sender, "the coordinator": coordID, "an ordinary worker": lxcWorkerID,
	} {
		for _, mail := range []bool{true, false} {
			if got := form(r, anchors(self), ready, mail).Compact(); bytes.Contains(got, []byte(r.Rooms.MailIn)) || bytes.Contains(got, []byte(r.Rooms.MailOut)) {
				t.Errorf("%s, ready %v, mail %v: %s syncs a mail room:\n%s", name, ready, mail, who, got)
			}
		}
	}
}

// SyncFilter and SyncFilterReAdd are the filters with no mail room read: the same bytes as the
// mail forms with it off, for every seat, and a team that declares no comms has the filters it
// always had, with or without the mail rooms in its roster.
func TestTheFiltersWithNoMailReadAreTheOldFilters(t *testing.T) {
	plain, rooms := testRoster(t), withComms(testRoster(t))
	for _, self := range []string{workerID, coordID, roomSeatID} {
		if a, b := SyncFilter(rooms, anchors(self), true).Compact(), SyncFilterMail(rooms, anchors(self), true, false).Compact(); !bytes.Equal(a, b) {
			t.Errorf("%s: SyncFilter differs from the mail form with nothing read:\n%s\n%s", self, a, b)
		}
		if a, b := SyncFilterReAdd(rooms, anchors(self), true).Compact(), SyncFilterReAddMail(rooms, anchors(self), true, false).Compact(); !bytes.Equal(a, b) {
			t.Errorf("%s: SyncFilterReAdd differs from the mail form with nothing read:\n%s\n%s", self, a, b)
		}
	}
	for _, self := range []string{workerID, coordID} {
		if a, b := SyncFilter(plain, anchors(self), true).Compact(), SyncFilterMail(withMailRooms(plain), anchors(self), true, true).Compact(); !bytes.Equal(a, b) {
			t.Errorf("%s: a roster that has mail rooms but no comms changed the filter:\n%s\n%s", self, a, b)
		}
	}
}
