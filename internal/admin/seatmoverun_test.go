package admin

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/term"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/apply"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/matrix/fakehs"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

const (
	betaServer = "beta.teamchat.internal"
	movedTo    = "myrepo.1+desk.podman"
)

// twoServers is alpha and beta, each applied against its own homeserver, with a second seat in
// alpha that carries every setting a move keeps.
func twoServers(t *testing.T) *world {
	t.Helper()
	w := newWorld(t)
	w.second = fakehs.New(fakehs.Options{ServerName: betaServer, Now: w.now, Quirks: fakehs.TuwunelQuirks()})
	if err := w.second.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := w.second.CheckModelled(); err != nil {
			t.Errorf("fakehs: %v", err)
		}
		if err := w.second.Close(); err != nil {
			t.Errorf("close: %v", err)
		}
	})
	w.second.AddUser(proto.AdminLocalpart, "pw", true)
	w.second.AddUser(betaCoord, "pw", false)
	w.secondAdmin = w.adminOf(t, w.second, betaServer)
	w.applied(t)
	doc := alphaDoc()
	team := docTeam(doc)
	team["team"], team["port"], team["coordinator"] = "beta", 8449, betaCoord
	in := encodeDoc(t, doc)
	w.ok(t, in, "team", "approve", "--team", "beta")
	w.ok(t, in, "team", "apply")
	w.ok(t, "", "seat", "add", "--team", "alpha", "--prefix", prefix, "--seat", "4", "--human-text", "false", "--until", "2999-01-01", "--note", "a short job")
	return w
}

const moving = "myrepo.4+desk.podman"

func move(handle string) []string {
	return []string{"seat", "move", "--from", "alpha", "--to", "beta", "--handle", handle}
}

func (w *world) rosterOf(t *testing.T, team paths.TeamID) apply.RosterFile {
	t.Helper()
	raw, err := os.ReadFile(w.root + paths.RosterFile(team))
	if err != nil {
		t.Fatal(err)
	}
	f, err := apply.DecodeRosterFile(raw, team)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// moved checks the seat is parked in alpha and enrolled in beta with its settings.
func (w *world) moved(t *testing.T) {
	t.Helper()
	if m := w.rosterOf(t, alpha(t)).Members[moving]; m.State != apply.MemberParked {
		t.Fatalf("alpha's seat: %+v", m)
	}
	f := w.rosterOf(t, beta(t))
	m := f.Members[movedTo]
	if m.State != apply.MemberEnrolled || m.HumanText || m.Until != "2999-01-01" || m.Note != "a short job" || f.Pending != nil {
		t.Fatalf("beta's seat: %+v pending %+v", m, f.Pending)
	}
}

func TestSeatMoveMovesTheSeat(t *testing.T) {
	w := twoServers(t)
	d := decodeDoc(t, w.ok(t, "", move(moving)...))
	if d.Handle != movedTo || d.Bundle == nil || d.Bundle.Team != "beta" || d.Bundle.Handle != movedTo {
		t.Fatalf("answer %+v", d)
	}
	if !slices.Contains(d.Notes, "then the session takes the new seat and releases the old") {
		t.Fatalf("notes %q", d.Notes)
	}
	w.moved(t)
	before := w.rosterOf(t, beta(t)).Seq
	again := decodeDoc(t, w.ok(t, "", move(moving)...))
	if len(again.Changed) != 0 || again.Bundle != nil || w.rosterOf(t, beta(t)).Seq != before {
		t.Fatalf("a finished move run again: %+v", again)
	}
}

// A move stopped in either step is finished by running it again.
func TestSeatMoveRunAgainFinishesAStoppedMove(t *testing.T) {
	for name, method := range map[string]string{"in the park": "ResetPassword", "in the add": "CreateAccount"} {
		t.Run(name, func(t *testing.T) {
			w := twoServers(t)
			w.crash = &crashing{method: method, n: 1}
			got := w.verb("", move(moving)...)
			if got.code == term.ExitOK || !strings.Contains(got.stderr, "the move stopped") || got.stdout != "" {
				t.Fatalf("stopped move: %+v", got)
			}
			w.crash = nil
			d := decodeDoc(t, w.ok(t, "", move(moving)...))
			if d.Bundle == nil || d.Bundle.Handle != movedTo {
				t.Fatalf("answer %+v", d)
			}
			w.moved(t)
		})
	}
}

// Someone who has gone back is not undone: the record is closed and nothing else changes.
func TestSeatMoveAfterGoingBackClosesTheRecord(t *testing.T) {
	w := twoServers(t)
	w.crash = &crashing{method: "CreateAccount", n: 1}
	w.verb("", move(moving)...)
	w.crash = nil
	w.ok(t, "", "seat", "remove", "--team", "beta", "--handle", movedTo)
	w.ok(t, "", "member", "return", "--team", "alpha", "--handle", moving, "--credential", "password")
	alphaSeq, betaSeq := w.rosterOf(t, alpha(t)).Seq, w.rosterOf(t, beta(t)).Seq
	got := w.verb("", move(moving)...)
	if got.code != ExitRefused || !strings.Contains(got.stderr, "gone back") {
		t.Fatalf("%+v", got)
	}
	if w.rosterOf(t, alpha(t)).Seq != alphaSeq || w.rosterOf(t, beta(t)).Seq != betaSeq {
		t.Fatal("a team changed")
	}
	if _, err := os.Stat(w.root + paths.SeatMove(alpha(t), beta(t), moving)); !os.IsNotExist(err) {
		t.Fatalf("the record is still there: %v", err)
	}
}

// A destination seat the record cannot prove finished or unfinished by this move stops the run.
func TestSeatMoveStopsOnADestinationSeatItCannotClaim(t *testing.T) {
	for step, says := range map[string]string{moveAdding: "member reissue", moveParked: "is taken"} {
		t.Run(step, func(t *testing.T) {
			w := twoServers(t)
			w.ok(t, "", move(moving)...)
			w.editFile(t, paths.SeatMove(alpha(t), beta(t), moving), `"step":"done"`, `"step":"`+step+`"`)
			seq := w.rosterOf(t, beta(t)).Seq
			got := w.verb("", move(moving)...)
			if got.code != ExitRefused || !strings.Contains(got.stderr, says) || got.stdout != "" {
				t.Fatalf("%+v", got)
			}
			if w.rosterOf(t, beta(t)).Seq != seq {
				t.Fatal("beta changed")
			}
		})
	}
}

// Another verb's unfinished operation is not finished on the way through a move.
func TestSeatMoveStopsOnAnotherUnfinishedOperation(t *testing.T) {
	w := twoServers(t)
	w.crash = &crashing{method: "CreateAccount", n: 1}
	w.verb("", move(moving)...)
	w.crash = nil
	w.editFile(t, paths.RosterFile(beta(t)), `"op":"member.add"`, `"op":"member.reissue"`)
	got := w.verb("", move(moving)...)
	if got.code != ExitRefused || !strings.Contains(got.stderr, "unfinished member.reissue") {
		t.Fatalf("%+v", got)
	}
}

// A move that cannot start says why and changes nothing.
func TestSeatMoveRefusesBeforeAnyChange(t *testing.T) {
	w := twoServers(t)
	w.ok(t, "", "seat", "add", "--team", "alpha", "--prefix", prefix, "--seat", "1")
	seq := w.rosterOf(t, alpha(t)).Seq
	got := w.verb("", move(coord)...)
	if got.code != ExitRefused || !strings.Contains(got.stderr, "is the coordinator") {
		t.Fatalf("%+v", got)
	}
	if w.rosterOf(t, alpha(t)).Seq != seq {
		t.Fatal("alpha changed")
	}
	if _, err := os.Stat(w.root + paths.SeatMove(alpha(t), beta(t), coord)); !os.IsNotExist(err) {
		t.Fatalf("a record: %v", err)
	}
}
