package teamsync

import (
	"slices"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/matrix"
)

// Plan 00008 Task 1.4: what a sync answer says of typing is, for each room whose answer holds an
// m.typing event, the team's humans in it; an agent in the list is not one, and a room whose
// answer says nothing of typing is left out, so it changes nothing.
func TestTypingByRoomKeepsTheHumansOfTheRoomsThatSaidSo(t *testing.T) {
	humans := []string{"@alice:example.org", "@bob:example.org"}
	join := map[string]matrix.RoomUpdate{
		"!main:example.org":      {Typing: []string{"@alice:example.org", "@repo.1+desk.podman:example.org"}, TypingKnown: true},
		"!questions:example.org": {Typing: []string{}, TypingKnown: true},
		"!other:example.org":     {},
	}
	got := typingByRoom(humans, join)
	if len(got) != 2 {
		t.Fatalf("typingByRoom = %v, want the two rooms that said so", got)
	}
	if main := got["!main:example.org"]; !slices.Equal(main, []string{"@alice:example.org"}) {
		t.Errorf("main = %v, want the human alone", main)
	}
	if q, ok := got["!questions:example.org"]; !ok || len(q) != 0 {
		t.Errorf("questions = %v, %v, want an empty list for nobody typing", q, ok)
	}
	if _, ok := got["!other:example.org"]; ok {
		t.Error("a room that said nothing of typing is reported")
	}
}
