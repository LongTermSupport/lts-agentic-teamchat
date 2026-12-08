package cli

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// help media says what the verb fetches, where it puts it, what it refuses and what it prints.
func TestHelpOfMediaSaysWhatItFetchesAndRefuses(t *testing.T) {
	var w world
	if w.run(digest, "help", "media") != term.ExitOK {
		t.Fatal(w.err.String())
	}
	help := w.out.String()
	for _, word := range []string{
		"teamchat media <event-id> [--room main|questions] [--out PATH] [--team T]",
		"image, file, audio or video", "20 MiB", "sha256", "refuses",
	} {
		if !strings.Contains(help, word) {
			t.Errorf("help media does not say %q:\n%s", word, help)
		}
	}
}

func TestMediaTakesAnEventAndItsFlags(t *testing.T) {
	for _, args := range [][]string{
		{"media", eventID},
		{"media", eventID, "--room", "questions", "--out", "/tmp/photo.png", "--team", "alpha"},
	} {
		inv, err := Parse(args)
		if err != nil || inv.Verb.Name != "media" || len(inv.Args) != 1 || inv.Args[0] != eventID {
			t.Errorf("%v: %+v %v", args, inv, err)
		}
	}
	for _, args := range [][]string{
		{"media"},
		{"media", "not-an-event"},
		{"media", eventID, "--room", "reports"},
		{"media", eventID, "--out"},
		{"media", eventID, eventID},
	} {
		if _, err := Parse(args); err == nil {
			t.Errorf("%v parsed", args)
		}
	}
}
