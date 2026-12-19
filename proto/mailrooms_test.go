package proto

import (
	"strings"
	"testing"
)

var (
	mailInRoom  = "!" + strings.Repeat("I", 43)
	mailOutRoom = "!" + strings.Repeat("O", 43)
)

func withMailRooms(r Roster) Roster {
	r.Rooms.MailIn = mailInRoom
	r.Rooms.MailOut = mailOutRoom
	return r
}

// Plan 00024 Task 1.2: a team record written before the mail rooms has none and encodes none; one
// with them round-trips, and each is a room of its own purpose.
func TestRosterMailRoomsAreOptional(t *testing.T) {
	r := testRoster(t)
	wire := string(r.Encode().Compact())
	if r.Rooms.MailIn != "" || r.Rooms.MailOut != "" || strings.Contains(wire, "mail") {
		t.Fatalf("a record without mail rooms: %+v %s", r.Rooms, wire)
	}
	back, err := DecodeRoster(withMailRooms(r).Encode(), testServer, testTeam, mainRoom)
	if err != nil || back.Rooms.MailIn != mailInRoom || back.Rooms.MailOut != mailOutRoom {
		t.Fatalf("a record with mail rooms: %v %+v", err, back.Rooms)
	}
	if back.Rooms.ID(PurposeMailIn) != mailInRoom || back.Rooms.ID(PurposeMailOut) != mailOutRoom {
		t.Fatalf("the rooms by purpose: %q %q", back.Rooms.ID(PurposeMailIn), back.Rooms.ID(PurposeMailOut))
	}
}

// A mail room is a room of its own: not main, not a side room, not the other mail room, and a
// room ID by grammar; a team has both mail rooms or neither (a half is a record that cannot work).
func TestRosterMailRoomsAreDistinctAndPaired(t *testing.T) {
	r := testRoster(t)
	cases := map[string]func(*Roster){
		"in is main":        func(x *Roster) { *x = withMailRooms(*x); x.Rooms.MailIn = mainRoom },
		"in is reports":     func(x *Roster) { *x = withMailRooms(*x); x.Rooms.MailIn = reportsRoom },
		"out is questions":  func(x *Roster) { *x = withMailRooms(*x); x.Rooms.MailOut = questionsRoom },
		"out is meta":       func(x *Roster) { *x = withMailRooms(*x); x.Rooms.Meta = metaRoom; x.Rooms.MailOut = metaRoom },
		"in is out":         func(x *Roster) { *x = withMailRooms(*x); x.Rooms.MailOut = mailInRoom },
		"in is not a room":  func(x *Roster) { *x = withMailRooms(*x); x.Rooms.MailIn = "!short" },
		"only in":           func(x *Roster) { x.Rooms.MailIn = mailInRoom },
		"only out":          func(x *Roster) { x.Rooms.MailOut = mailOutRoom },
		"out is not a room": func(x *Roster) { *x = withMailRooms(*x); x.Rooms.MailOut = "not a room" },
	}
	for name, mutate := range cases {
		bad := r
		mutate(&bad)
		if err := bad.Validate(testServer, testTeam, mainRoom); rosterRule(err) != "rooms" {
			t.Errorf("%s: %v", name, err)
		}
	}
	if err := withMailRooms(r).Validate(testServer, testTeam, mainRoom); err != nil {
		t.Fatalf("a valid pair: %v", err)
	}
}

// A reader from before the mail rooms reads a roster that carries them: its `rooms` section names
// reports and questions and takes the rest as it takes meta's absence, so the two new keys are not
// a refusal. The decode below is that reader's: the keys are present and the three it knows are read.
func TestAnOlderReaderIgnoresTheMailRoomKeys(t *testing.T) {
	r := withMailRooms(testRoster(t))
	rooms := r.Rooms.Encode()
	for _, key := range []string{"mail_in", "mail_out"} {
		if _, ok := rooms.Get(key); !ok {
			t.Fatalf("the rooms section carries no %q: %s", key, rooms.Compact())
		}
	}
	for _, key := range []string{"reports", "questions"} {
		if _, ok := rooms.Get(key); !ok {
			t.Fatalf("the rooms section lost %q", key)
		}
	}
}
