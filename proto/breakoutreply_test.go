package proto

import "testing"

// Plan 00028 Task 3.1 (the composing half): a seat answers in the room it was addressed in. With
// two breakout rooms and one seat, each reply lands in the room it answers and never in the other.
// What a delivery shows of its room, and what the store keeps of it, is a wire change and is not
// in this slice (see the plan).

func replyIn(t *testing.T, origin Origin) Outgoing {
	t.Helper()
	out := mustSend(t)(composer(t, coordID).Text(Text{To: []string{aliceID}, Text: "On it."}, otherEvent, "to alice"))
	got, err := out.AnsweringIn(origin)
	if err != nil {
		t.Fatalf("AnsweringIn %+v: %v", origin, err)
	}
	return got
}

func TestEachReplyLandsInTheBreakoutRoomItAnswers(t *testing.T) {
	first := replyIn(t, Origin{Purpose: PurposeBreakout, Room: "!first:" + testServer})
	second := replyIn(t, Origin{Purpose: PurposeBreakout, Room: "!second:" + testServer})
	if first.Purpose != PurposeBreakout || first.Room != "!first:"+testServer {
		t.Errorf("the reply to the first room went to %q %q", first.Purpose, first.Room)
	}
	if second.Purpose != PurposeBreakout || second.Room != "!second:"+testServer {
		t.Errorf("the reply to the second room went to %q %q", second.Purpose, second.Room)
	}
}

func TestAReplyToATeamRoomKeepsItsPurposeAndNamesNoBreakoutRoom(t *testing.T) {
	got := replyIn(t, Origin{Purpose: PurposeMain})
	if got.Purpose != PurposeMain || got.Room != "" {
		t.Errorf("a reply answering main went to %q %q", got.Purpose, got.Room)
	}
}

// An Outgoing that already names a breakout room is answered to that room alone: a second answer,
// or one to a team room, never moves it to another room (review finding F1).
func TestAnOutgoingAlreadyInARoomIsNeverMovedToAnother(t *testing.T) {
	first := replyIn(t, Origin{Purpose: PurposeBreakout, Room: "!first:" + testServer})
	if _, err := first.AnsweringIn(Origin{Purpose: PurposeBreakout, Room: "!second:" + testServer}); err == nil {
		t.Error("a reply in the first room was moved to the second")
	}
	if _, err := first.AnsweringIn(Origin{Purpose: PurposeMain}); err == nil {
		t.Error("a reply in a breakout room was answered to main and left in the breakout room")
	}
	same, err := first.AnsweringIn(Origin{Purpose: PurposeBreakout, Room: "!first:" + testServer})
	if err != nil || same.Room != "!first:"+testServer {
		t.Errorf("the same room again: %+v, %v", same.Room, err)
	}
}

func TestABreakoutOriginWithNoRoomIsRefused(t *testing.T) {
	out := mustSend(t)(composer(t, coordID).Text(Text{To: []string{aliceID}, Text: "On it."}, otherEvent, "to alice"))
	if _, err := out.AnsweringIn(Origin{Purpose: PurposeBreakout}); err == nil {
		t.Error("a reply to a breakout room that names none was composed")
	}
	if _, err := out.AnsweringIn(Origin{Purpose: PurposeMain, Room: "!x:" + testServer}); err == nil {
		t.Error("a team room's origin carrying a breakout room id was accepted")
	}
	if _, err := out.AnsweringIn(Origin{Purpose: "nonsense"}); err == nil {
		t.Error("an origin of no purpose was accepted")
	}
}
