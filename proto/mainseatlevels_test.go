package proto

import "testing"

// Plan 00024 Task 1.6: main's power levels are the same for every team, one that declares a room seat
// included. The members' own check of a room's power levels (I3) lets no event type other than
// m.room.message be posted by the room's top poster, so the notice the room seat posts is a message,
// and what the seat may post in main is a reader's drop and not the homeserver's limit. The owner may
// choose to change that (the plan's open defect); until then this form is the one that every member
// trusts.

func mainLevelsOf(t *testing.T, r Roster) string {
	t.Helper()
	ids := RoomIDs{Main: mainRoom, Reports: reportsRoom, Questions: questionsRoom, Meta: metaRoom, MailIn: mailInRoom, MailOut: mailOutRoom}
	return string(stateOf(t, specFor(t, Desired(testServer, r, ids, "", ""), PurposeMain), PowerLevelsType).Compact())
}

func TestAMainRoomWithARoomSeatIsTheFormEveryTeamHas(t *testing.T) {
	plain, seat := mainLevelsOf(t, testRoster(t)), mainLevelsOf(t, withComms(testRoster(t)))
	if plain != seat {
		t.Errorf("main's power levels differ for a team with a room seat:\n plain %s\n seat  %s", plain, seat)
	}
}
