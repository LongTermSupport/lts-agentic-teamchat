package admin

import (
	"bytes"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/term"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
)

// Plan 00024 Task 1.9: an approved comms declaration that apply refuses writes nothing at all. The
// refusal is the whole run: no human is created, no room, no mirror, no state event, the roster and
// rooms files keep their bytes, and the health tick's mirror beat writes nothing for it either. The
// declaration is approved and valid; the account named is what is wrong, so the same refusal comes
// on every run until the account is mended.

// writesSince are the requests since mark that change something on the homeserver.
func (w *world) writesSince(mark int) []string {
	var out []string
	for _, r := range w.srv.Requests()[mark:] {
		if r.Method != http.MethodGet {
			out = append(out, r.Method+" "+r.Path)
		}
	}
	return out
}

func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// fileIs reports a file that is no longer the bytes it had.
func fileIs(t *testing.T, name, path string, want []byte, run int) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(got, want) {
		t.Errorf("run %d: the %s file changed (read error %v)", run, name, err)
	}
}

// beatIsRefusedAndWritesNothing is the mirror beat of the refused channel: refused for the reason the
// apply was (the roster the files make does not hold the channel's accounts, so a beat that failed
// for another cause would not pin the rule), and with nothing written to the homeserver since mark.
func (w *world) beatIsRefusedAndWritesNothing(t *testing.T, mark int) {
	t.Helper()
	beat := ChildMirror{Child: inProcessChild{w: w}, Root: w.root}
	err := beat.Beat(t.Context(), alpha(t))
	if err == nil {
		t.Errorf("the mirror beat of a refused channel reported success")
	} else if !strings.Contains(err.Error(), "does not make a valid roster") || !strings.Contains(err.Error(), "comms") {
		t.Errorf("the beat of a refused channel failed for another cause: %v", err)
	}
	if got := w.writesSince(mark); len(got) != 0 {
		t.Errorf("the beat of a refused channel wrote %v", got)
	}
	if n := w.mirrorWrites(mark); n != 0 {
		t.Errorf("the beat wrote the mirror %d times for a refused channel", n)
	}
}

func TestARefusedCommsWritesNothingAndTheBeatWritesNothingForIt(t *testing.T) {
	w := commsWorld(t)
	// Parking the sender is itself the first refused run: the member is parked and the channel that
	// names it is then not applied. What follows is the state after it, run again.
	if out := w.verb("", "member", "park", "--team", "alpha", "--handle", "myrepo.4+desk.podman"); out.code == term.ExitOK {
		t.Fatalf("parking the declared sender was not refused: %s", out.stdout)
	}
	rosterPath := w.root + paths.RosterFile(alpha(t))
	roomsPath := w.root + paths.RoomsFile(alpha(t))
	roster, rooms := mustRead(t, rosterPath), mustRead(t, roomsPath)
	d := alphaDoc()
	docTeam(d)["comms"] = map[string]any{
		"reader": "myrepo.3+desk.podman", "sender": "myrepo.4+desk.podman", "room_seat": "myrepo.5+desk.podman",
	}
	in := encodeDoc(t, d)
	mark := len(w.srv.Requests())

	for run := 1; run <= 2; run++ {
		out := w.verb(in, "team", "apply")
		if out.code == term.ExitOK {
			t.Fatalf("run %d: apply of a channel naming a parked sender succeeded: %s", run, out.stdout)
		}
		if !strings.Contains(out.stderr, "comms") || !strings.Contains(out.stderr, "not applied") {
			t.Errorf("run %d: the refusal does not say the channel is not applied: %q", run, out.stderr)
		}
		if got := w.writesSince(mark); len(got) != 0 {
			t.Errorf("run %d: a refused channel wrote %v", run, got)
		}
		fileIs(t, "roster", rosterPath, roster, run)
		fileIs(t, "rooms", roomsPath, rooms, run)
	}
	w.beatIsRefusedAndWritesNothing(t, mark)
}
