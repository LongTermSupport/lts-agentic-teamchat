package pinnote

import (
	"context"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// A note longer than the bound is cut in its middle with a gap, to the bound exactly or under it,
// and never in the middle of a character, whatever the width of the characters it is made of.
func TestBoundedCutsLongTextInTheMiddleAtCharacterBoundaries(t *testing.T) {
	for _, unit := range []string{"é", "€", "😀"} {
		text := strings.Repeat(unit, proto.MaxText/len(unit)+50)
		got := bounded(text)
		if len(got) > proto.MaxText || !utf8.ValidString(got) || !strings.Contains(got, " … ") {
			t.Errorf("%q: %d bytes, valid %v, gap %v", unit, len(got), utf8.ValidString(got), strings.Contains(got, " … "))
		}
	}
	if short := "short note"; bounded(short) != short {
		t.Errorf("a note under the bound was changed: %q", bounded(short))
	}
}

// A call that fails in transit (here, a context that is already cancelled) is a line that says the
// team was not told, and nothing reaches the coordinator.
func TestTellTeamWhoseCallFailsInTransit(t *testing.T) {
	w := newWorld(t, true)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	line := tellTeam(ctx, w.heldSeat(t, worker), note)
	if !strings.HasPrefix(line, "not told: ") || line == "not told: " {
		t.Fatalf("tellTeam = %q", line)
	}
	if got := w.texts(t); len(got) != 0 {
		t.Errorf("texts to the coordinator = %q", got)
	}
}

// A note the composer refuses (an empty one) is a why that says the note does not compose, and
// nothing is sent.
func TestTellWhenTheNoteDoesNotCompose(t *testing.T) {
	w := newWorld(t, true)
	c := &fakeClient{real: w.client(t, worker)}
	why, err := Tell(t.Context(), c, w.seat(worker), "")
	if err != nil || !strings.Contains(why, "the note does not compose") || c.sent != 0 {
		t.Fatalf("Tell = %q, %v, %d sent", why, err, c.sent)
	}
}
