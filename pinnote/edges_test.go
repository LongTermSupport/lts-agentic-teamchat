package pinnote

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// holdHeld makes a pool seat of team and name for checkout, under the state home of home, with a
// held/ whose held.json says the seat is held (complete) or not; seatDir, when it is not "", is
// the pair copied into held/.
func holdHeld(t *testing.T, home, checkout, teamName, seatName, seatDir string, complete bool) {
	t.Helper()
	store, err := paths.SeatStore(filepath.Join(home, ".local", "state"))
	if err != nil {
		t.Fatal(err)
	}
	key, err := paths.CheckoutKeyOf(checkout)
	if err != nil {
		t.Fatal(err)
	}
	tm, err := paths.ParseTeamID(teamName)
	if err != nil {
		t.Fatal(err)
	}
	name, err := paths.ParseSeatName(seatName)
	if err != nil {
		t.Fatal(err)
	}
	held := store.PoolSeat(key, tm, name).Held()
	if seatDir != "" {
		copyPair(t, seatDir, held)
	} else if err := os.MkdirAll(held, 0o700); err != nil {
		t.Fatal(err)
	}
	if complete {
		record := `{"v":1,"session":"s1","claim":"0123456789abcdef","since_ms":1}`
		if err := os.WriteFile(filepath.Join(held, "held.json"), []byte(record), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// A checkout that holds seats in several teams tells each team's coordinator once, one line per
// team in team order: a team's second seat is not told again, a seat whose holding is incomplete
// tells nobody, and a team whose held pair cannot be read says so in its own line.
func TestCoordinatorsTellsEachTeamOnceAndNamesTheOnesNotTold(t *testing.T) {
	w := newWorld(t, true)
	home := t.TempDir()
	if err := os.Chmod(home, 0o700); err != nil {
		t.Fatal(err)
	}
	checkout := filepath.Join(home, "app")
	pair := w.heldSeat(t, worker)
	holdHeld(t, home, checkout, "alpha", "seat-a", pair, true)
	holdHeld(t, home, checkout, "alpha", "seat-b", pair, true)
	holdHeld(t, home, checkout, "beta", "seat-c", pair, false)
	holdHeld(t, home, checkout, "gamma", "seat-d", "", true)
	getenv := func(name string) string {
		if name == "HOME" {
			return home
		}
		return ""
	}
	lines := Coordinators(t.Context(), getenv, checkout, note)
	if len(lines) != 2 || lines[0] != "team alpha: its coordinator was told" ||
		!strings.HasPrefix(lines[1], "team gamma: not told: its seat's bundle could not be read") {
		t.Fatalf("Coordinators = %q", lines)
	}
	if got := w.texts(t); !slices.Equal(got, []string{note}) {
		t.Errorf("texts to the coordinator = %q, want the note once", got)
	}
}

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

// Both ends of a long note survive the cut: its beginning is kept as it is, its last keptTail
// bytes are kept as they are, and what comes between is the gap, to the bound exactly.
func TestBoundedKeepsBothEndsOfALongNote(t *testing.T) {
	text := "START " + strings.Repeat("x", proto.MaxText*2) + " END"
	got := bounded(text)
	if len(got) != proto.MaxText {
		t.Errorf("cut note is %d bytes, want %d", len(got), proto.MaxText)
	}
	if !strings.HasPrefix(got, "START x") {
		t.Errorf("the beginning of the note was not kept: %.20q", got)
	}
	if !strings.HasSuffix(got, text[len(text)-keptTail:]) || !strings.HasSuffix(got, " END") {
		t.Errorf("the end of the note was not kept: %q", got[len(got)-20:])
	}
	if strings.Count(got, " … ") != 1 {
		t.Errorf("the cut note has %d gaps, want 1", strings.Count(got, " … "))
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
