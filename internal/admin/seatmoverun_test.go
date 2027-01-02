package admin

import (
	"errors"
	"os"
	"regexp"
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
	if got.code != ExitRefused || !strings.Contains(got.stderr, "not as the move recorded it") {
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
	for step, says := range map[string]string{moveAdding: "adds nothing", moveParked: "is taken"} {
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

// stoppedBeforeClaim is a move that parked the seat and failed in the add before the new seat
// was claimed.
func stoppedBeforeClaim(t *testing.T) *world {
	t.Helper()
	w := twoServers(t)
	w.crash = &crashing{method: "Account", n: 1}
	if got := w.verb("", move(moving)...); got.code == term.ExitOK {
		t.Fatalf("the move did not stop: %+v", got)
	}
	w.crash = nil
	return w
}

// refusedUnchanged runs the move again and wants a refusal that says so and changes no team.
func (w *world) refusedUnchanged(t *testing.T, says string) {
	t.Helper()
	alphaSeq, betaSeq := w.rosterOf(t, alpha(t)).Seq, w.rosterOf(t, beta(t)).Seq
	got := w.verb("", move(moving)...)
	if got.code != ExitRefused || !strings.Contains(got.stderr, says) || got.stdout != "" {
		t.Fatalf("want a refusal saying %q: %+v", says, got)
	}
	if w.rosterOf(t, alpha(t)).Seq != alphaSeq || w.rosterOf(t, beta(t)).Seq != betaSeq {
		t.Fatal("a team changed")
	}
}

// An unfinished add of the destination handle that another party asked for is never finished by
// the move, which would hand over that party's seat.
func TestSeatMoveNeverFinishesAnotherPartysAdd(t *testing.T) {
	w := stoppedBeforeClaim(t)
	w.crash = &crashing{method: "CreateAccount", n: 1}
	w.verb("", "member", "add", "--team", "beta", "--prefix", prefix, "--seat", "1", "--kind", "podman",
		"--human-text", "false", "--until", "2999-01-01", "--note", "a short job", "--credential", "password")
	w.crash = nil
	w.refusedUnchanged(t, "that is not this move's")
	// Once their add is finished, the number is theirs.
	w.ok(t, "", "member", "add", "--team", "beta", "--prefix", prefix, "--seat", "1", "--kind", "podman",
		"--human-text", "false", "--until", "2999-01-01", "--note", "a short job", "--credential", "password")
	w.refusedUnchanged(t, "is taken")
}

// A record that says the add was asked for but not that it claimed the seat proves nothing.
func TestSeatMoveNeedsProofThatAnUnfinishedAddIsItsOwn(t *testing.T) {
	w := twoServers(t)
	w.crash = &crashing{method: "CreateAccount", n: 1}
	w.verb("", move(moving)...)
	w.crash = nil
	name := w.root + paths.SeatMove(alpha(t), beta(t), moving)
	raw, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	unproven := regexp.MustCompile(`"claim_ms":[0-9]+`).ReplaceAll(raw, []byte(`"claim_ms":0`))
	if err := os.WriteFile(name, unproven, 0o600); err != nil {
		t.Fatal(err)
	}
	w.refusedUnchanged(t, "cannot tell")
}

// A finished move is only "done" while both seats are as it left them.
func TestSeatMoveDoneChecksTheNewSeat(t *testing.T) {
	w := twoServers(t)
	w.ok(t, "", move(moving)...)
	w.ok(t, "", "seat", "remove", "--team", "beta", "--handle", movedTo)
	w.refusedUnchanged(t, "is parked in beta")
}

// A seat that was brought back after the move stopped is not moved on the old record, whatever
// was done with it since.
func TestSeatMoveClosesARecordTheSeatHasLeftBehind(t *testing.T) {
	back := []string{"member", "return", "--team", "alpha", "--handle", moving, "--credential", "password"}
	t.Run("parked again after a return", func(t *testing.T) {
		w := stoppedBeforeClaim(t)
		w.ok(t, "", back...)
		w.ok(t, "", "member", "park", "--team", "alpha", "--handle", moving)
		w.refusedUnchanged(t, "not as the move recorded it")
	})
	t.Run("returned over an unfinished park", func(t *testing.T) {
		w := twoServers(t)
		w.crash = &crashing{method: "ResetPassword", n: 1}
		w.verb("", move(moving)...)
		w.crash = nil
		w.ok(t, "", back...)
		w.refusedUnchanged(t, "not as the move recorded it")
	})
}

// A move gone on with is held to what a new one is.
func TestSeatMoveRunAgainRefusesACoordinator(t *testing.T) {
	w := stoppedBeforeClaim(t)
	w.editFile(t, paths.RosterFile(alpha(t)), `"coordinator":null`, `"coordinator":"`+moving+`"`)
	w.refusedUnchanged(t, "is the coordinator")
}

// A record that names what this move could not have written is refused by name.
func TestSeatMoveRefusesAForeignRecord(t *testing.T) {
	w := stoppedBeforeClaim(t)
	w.editFile(t, paths.SeatMove(alpha(t), beta(t), moving), movedTo, "otherrepo.9+desk.podman")
	got := w.verb("", move(moving)...)
	if got.code == term.ExitOK || !strings.Contains(got.stderr, "not a record of this move") || got.stdout != "" {
		t.Fatalf("%+v", got)
	}
}

// says runs the move, or its preview, and wants a refusal or a stop holding every phrase.
func (w *world) says(t *testing.T, args []string, phrases ...string) {
	t.Helper()
	got := w.verb("", args...)
	for _, phrase := range phrases {
		if got.code == term.ExitOK || !strings.Contains(got.stderr, phrase) || got.stdout != "" {
			t.Fatalf("%v: want %q in %+v", args, phrase, got)
		}
	}
}

// Going back needs to know which seat in the destination is the move's to remove. The stopped
// move and its preview say so, from the record, never from the number alone.
func TestSeatMoveSaysWhichSeatItMade(t *testing.T) {
	preview := append(move(moving), "--dry-run")
	add := []string{"member", "add", "--team", "beta", "--prefix", prefix, "--seat", "1", "--kind", "podman", "--human-text", "true", "--credential", "password"}
	t.Run("nothing made, and the number taken since", func(t *testing.T) {
		w := twoServers(t)
		w.crash = &crashing{method: "Account", n: 1}
		w.says(t, move(moving), "the move stopped", "made nothing in beta")
		w.crash = nil
		w.ok(t, "", add...)
		w.says(t, preview, "a move is under way", "made nothing in beta", "member list")
	})
	t.Run("made, and finished by another verb", func(t *testing.T) {
		w := twoServers(t)
		w.crash = &crashing{method: "CreateAccount", n: 1}
		w.says(t, move(moving), "the move made "+movedTo+" in beta")
		w.crash = nil
		w.ok(t, "", "seat", "add", "--team", "beta", "--prefix", "otherrepo+desk.podman")
		w.says(t, preview, "the move made "+movedTo+" in beta")
	})
}

// A finished move whose old seat alone was brought back is not made a second time while its new
// seat is still there.
func TestSeatMoveRefusesWhileTheEarlierMovesSeatIsStillThere(t *testing.T) {
	w := twoServers(t)
	w.ok(t, "", move(moving)...)
	w.ok(t, "", "member", "return", "--team", "alpha", "--handle", moving, "--credential", "password")
	w.refusedUnchanged(t, movedTo+" in beta is still there")
}

// A park that someone has since undone is not the move's, even when the seat is parked again.
func TestSeatMoveClosesWhenAStoppedParkWasUndone(t *testing.T) {
	w := twoServers(t)
	w.crash = &crashing{method: "ResetPassword", n: 1}
	w.verb("", move(moving)...)
	w.crash = nil
	w.ok(t, "", "member", "return", "--team", "alpha", "--handle", moving, "--credential", "password")
	w.ok(t, "", "seat", "remove", "--team", "alpha", "--handle", moving)
	w.refusedUnchanged(t, "not as the move recorded it")
}

// A finished move is not made twice while the seat it made is live, whatever was done with
// that seat since.
func TestSeatMoveRefusesASecondSeatAfterTheNewOneWasBroughtBack(t *testing.T) {
	w := twoServers(t)
	w.ok(t, "", move(moving)...)
	w.ok(t, "", "seat", "remove", "--team", "beta", "--handle", movedTo)
	w.ok(t, "", "member", "return", "--team", "beta", "--handle", movedTo, "--credential", "password")
	w.ok(t, "", "member", "return", "--team", "alpha", "--handle", moving, "--credential", "password")
	w.refusedUnchanged(t, movedTo+" in beta is still there")
}

// An add that made the seat and could not hand over its credential is finished by the next run,
// which says how to get one.
func TestSeatMoveFinishesAfterACredentialThatWasNotHandedOver(t *testing.T) {
	w := twoServers(t)
	w.bundleErr = errors.New("no bundle")
	w.says(t, move(moving), "the move stopped", "the move made "+movedTo+" in beta")
	w.bundleErr = nil
	d := decodeDoc(t, w.ok(t, "", move(moving)...))
	if d.Bundle != nil || len(d.Notes) != 1 || !strings.Contains(d.Notes[0], "member reissue") {
		t.Fatalf("answer %+v", d)
	}
	again := decodeDoc(t, w.ok(t, "", move(moving)...))
	if len(again.Changed) != 0 {
		t.Fatalf("the record is not done: %+v", again)
	}
}

// A handle retired by the add holds nothing to remove, and the words do not ask for it.
func TestSeatMoveSaysARetiredHandleHoldsNothing(t *testing.T) {
	w := twoServers(t)
	w.second.AddUser(movedTo, "pw", false)
	if err := w.secondAdmin.SetDeactivated(t.Context(), proto.UserID(movedTo, betaServer), true); err != nil {
		t.Fatal(err)
	}
	got := w.verb("", move(moving)...)
	if got.code == term.ExitOK || !strings.Contains(got.stderr, "member list") || strings.Contains(got.stderr, "seat remove") {
		t.Fatalf("%+v", got)
	}
}

// A closed move says what it knows, which is that the seat is not as it was recorded, and how
// to start again.
func TestSeatMoveClosedSaysHowToStartAgain(t *testing.T) {
	w := twoServers(t)
	w.crash = &crashing{method: "ResetPassword", n: 1}
	w.verb("", move(moving)...)
	w.crash = nil
	w.says(t, append(move(moving), "--dry-run"), "to go on with it")
	w.ok(t, "", "member", "return", "--team", "alpha", "--handle", moving, "--credential", "password")
	got := w.verb("", move(moving)...)
	if got.code == term.ExitOK || !strings.Contains(got.stderr, "not as the move recorded it") ||
		!strings.Contains(got.stderr, "member list") || strings.Contains(got.stderr, "member return") {
		t.Fatalf("%+v", got)
	}
}

// A seat that is no longer enrolled is not offered a new credential.
func TestSeatMoveOffersNoReissueOfAParkedSeat(t *testing.T) {
	w := twoServers(t)
	w.crash = &crashing{method: "CreateAccount", n: 1}
	w.verb("", move(moving)...)
	w.crash = nil
	w.ok(t, "", "seat", "add", "--team", "beta", "--prefix", "otherrepo+desk.podman")
	w.ok(t, "", "seat", "remove", "--team", "beta", "--handle", movedTo)
	got := w.verb("", move(moving)...)
	if got.code == term.ExitOK || !strings.Contains(got.stderr, "the move adds nothing") || strings.Contains(got.stderr, "member reissue") {
		t.Fatalf("%+v", got)
	}
}

// The preview of a move stopped before its park asks for no return of a seat that never left.
func TestSeatMovePreviewAsksNoReturnOfAnEnrolledSeat(t *testing.T) {
	w := twoServers(t)
	w.crash = &crashing{method: "ResetPassword", n: 1}
	w.verb("", move(moving)...)
	w.crash = nil
	w.ok(t, "", "member", "return", "--team", "alpha", "--handle", moving, "--credential", "password")
	got := w.verb("", append(move(moving), "--dry-run")...)
	if got.code == term.ExitOK || !strings.Contains(got.stderr, "under way") || strings.Contains(got.stderr, "member return") {
		t.Fatalf("%+v", got)
	}
}

// The help says what a run again does: it goes on, and finishes only when it can.
func TestSeatMoveHelpPromisesNoFinish(t *testing.T) {
	for _, phrase := range []string{"gone on with by running it again", "finishes it or says why it"} {
		if !strings.Contains(seatMoveHelp, phrase) {
			t.Errorf("the help has no %q: %q", phrase, seatMoveHelp)
		}
	}
}
