package proto

import (
	"testing"
)

// Plan 00024 Task 1.6, the homeserver's own limit: the room seat reads text an outsider steers and
// has its token in its bundle, so a reader that drops its post is not enough, a human's client of main
// would still show it and a mention would still notify. In main the seat holds the level of the mail
// notice's event type alone, and m.room.message sits one level above it, so a hand-posted message
// fails at the homeserver. Every other member is raised to the message level.

func mainLevels(t *testing.T, r Roster) (users map[string]int64, events map[string]int64, usersDefault int64) {
	t.Helper()
	ids := RoomIDs{Main: mainRoom, Reports: reportsRoom, Questions: questionsRoom, Meta: metaRoom, MailIn: mailInRoom, MailOut: mailOutRoom}
	for _, spec := range Desired(testServer, r, ids, "", "") {
		if spec.Purpose != PurposeMain {
			continue
		}
		for _, e := range spec.State {
			if e.Type != PowerLevelsType {
				continue
			}
			users, events = map[string]int64{}, map[string]int64{}
			if u, ok := e.Content.Get("users"); ok {
				for _, m := range u.Members() {
					users[m.Key] = m.Val.Int()
				}
			}
			if ev, ok := e.Content.Get("events"); ok {
				for _, m := range ev.Members() {
					events[m.Key] = m.Val.Int()
				}
			}
			if d, ok := e.Content.Get("users_default"); ok {
				usersDefault = d.Int()
			}
			return users, events, usersDefault
		}
	}
	t.Fatal("no power levels in main's spec")
	return nil, nil, 0
}

func levelOf(users map[string]int64, def int64, id string) int64 {
	if l, ok := users[id]; ok {
		return l
	}
	return def
}

func TestTheRoomSeatCannotSendAMessageInMainButCanSendTheNotice(t *testing.T) {
	r := withComms(testRoster(t))
	users, events, def := mainLevels(t, r)
	seat := levelOf(users, def, roomSeatID)
	msg, ok := events[MessageType]
	if !ok {
		t.Fatal("main's power levels name no level for m.room.message")
	}
	if seat >= msg {
		t.Errorf("the room seat's level %d can send m.room.message (needs %d)", seat, msg)
	}
	notice, ok := events[MailNoticeType]
	if !ok {
		t.Fatalf("main's power levels name no level for %s", MailNoticeType)
	}
	if seat < notice {
		t.Errorf("the room seat's level %d cannot send the mail notice (needs %d)", seat, notice)
	}
}

// Every other member still posts in main: the humans and the agents alike are at the message level or
// above, so raising the bar for the seat takes nothing from them.
func TestEveryMemberButTheRoomSeatStillSendsMessagesInMain(t *testing.T) {
	r := withComms(testRoster(t))
	users, events, def := mainLevels(t, r)
	msg := events[MessageType]
	for id := range r.Members {
		// The reader and the sender are in a mail room each and not in main.
		if id == roomSeatID || id == r.Comms.Reader || id == r.Comms.Sender {
			continue
		}
		if l := levelOf(users, def, id); l < msg {
			t.Errorf("member %s at level %d cannot send m.room.message (needs %d)", id, l, msg)
		}
	}
	for _, h := range r.Humans {
		if l := levelOf(users, def, h); l < msg {
			t.Errorf("human %s at level %d cannot send m.room.message (needs %d)", h, l, msg)
		}
	}
}

// A team that does not declare the channel has main as it was: messages open to everyone and no
// level for the notice.
func TestAMainRoomWithNoChannelIsAsItWas(t *testing.T) {
	_, events, def := mainLevels(t, testRoster(t))
	if events[MessageType] != def {
		t.Errorf("m.room.message at %d, users_default %d: open to everyone is the form without the channel", events[MessageType], def)
	}
	if _, has := events[MailNoticeType]; has {
		t.Error("a team with no channel names a level for the mail notice")
	}
}
