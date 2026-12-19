package apply

import (
	"errors"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

const (
	mailReader = "mailin.5+desk.podman"
	mailSender = "mailout.6+desk.podman"
	mailSeat   = "mailseat.7+desk.podman"
)

// commsFile is a roster file of a team whose coordinator and one worker are enrolled, with the
// three comms handles enrolled too when with is true.
func commsFile(with bool) RosterFile {
	f := NewRosterFile(alphaID())
	f.Rev, f.Coordinator = 4, coord
	f.Humans["alice"] = Human{State: HumanEnrolled}
	f.Members[coord] = enrolled()
	f.Members[other] = enrolled()
	if with {
		for _, h := range []string{mailReader, mailSender, mailSeat} {
			f.Members[h] = enrolled()
		}
	}
	return f
}

// Plan 00024 Task 1.8: the declared channel reaches the derived roster as user ids, so the rooms
// engine makes the mail rooms and keeps the reader and the sender out of the others.
func TestDeriveRosterCarriesTheDeclaredComms(t *testing.T) {
	team := input(t, teamDoc()).Team
	team.Comms = proto.Comms{Reader: mailReader, Sender: mailSender, RoomSeat: mailSeat}
	r, err := DeriveRoster(commsFile(true), team, true)
	if err != nil {
		t.Fatal(err)
	}
	want := proto.Comms{Reader: user(mailReader), Sender: user(mailSender), RoomSeat: user(mailSeat)}
	if r.Comms != want {
		t.Errorf("derived Comms = %+v, want %+v", r.Comms, want)
	}
	for _, h := range []string{mailReader, mailSender, mailSeat} {
		if got := r.Members[user(h)].Role; got != proto.RoleWorker {
			t.Errorf("%s is a %q, want a worker", h, got)
		}
	}
}

// A team that declares none derives the roster it always did: no comms, and the accounts that
// happen to be enrolled are ordinary members.
func TestDeriveRosterOfATeamWithNoCommsIsAsBefore(t *testing.T) {
	team := input(t, teamDoc()).Team
	r, err := DeriveRoster(commsFile(true), team, true)
	if err != nil {
		t.Fatal(err)
	}
	if r.Comms != (proto.Comms{}) {
		t.Errorf("derived Comms = %+v for a team that declares none", r.Comms)
	}
}

// Fail fast: a declared account that is not an enrolled member of the team cannot be a mail
// account, so the roster is refused and nothing is made from it.
func TestDeriveRosterRefusesACommsAccountThatIsNotEnrolled(t *testing.T) {
	team := input(t, teamDoc()).Team
	team.Comms = proto.Comms{Reader: mailReader, Sender: mailSender, RoomSeat: mailSeat}
	if _, err := DeriveRoster(commsFile(false), team, true); err == nil {
		t.Fatal("a roster naming comms accounts that are not enrolled was derived")
	}
	f := commsFile(true)
	parked := f.Members[mailSender]
	parked.State = MemberParked
	f.Members[mailSender] = parked
	if _, err := DeriveRoster(f, team, true); err == nil {
		t.Fatal("a roster naming a parked sender was derived")
	}
}

// go-qa-ci's check: a declaration that sets comms and was not approved changes nothing. The run
// is refused at the gate, naming the field, before any call to the homeserver, so no room is made
// and no mirror is written.
func TestACommsDeclarationNotApprovedIsRefusedBeforeAnyCall(t *testing.T) {
	w := newWorld(t)
	w.applied(t, teamDoc())
	doc := teamDoc()
	docTeam(doc)["comms"] = map[string]any{"reader": mailReader, "sender": mailSender, "room_seat": mailSeat}
	mark := w.mark()
	_, err := Run(t.Context(), w.deps(), input(t, doc))
	e, ok := errors.AsType[*Error](err)
	if !ok || e.Step != StepGate || !e.Drift {
		t.Fatalf("err = %v", err)
	}
	want := "SECURITY\talpha\tcomms\t- -> " + mailReader + "," + mailSender + "," + mailSeat
	if !strings.Contains(err.Error(), want) || w.mark() != mark {
		t.Fatalf("refusal %v after %d requests, want the line %q and none", err, w.mark()-mark, want)
	}
}

// Removing an approved comms is a change too: it is refused until approved, so it is no
// unapproved way to put the reader back into main.
func TestRemovingAnApprovedCommsIsRefusedBeforeAnyCall(t *testing.T) {
	w := newWorld(t)
	w.applied(t, teamDoc())
	with := teamDoc()
	docTeam(with)["comms"] = map[string]any{"reader": mailReader, "sender": mailSender, "room_seat": mailSeat}
	w.approve(t, input(t, with))
	mark := w.mark()
	_, err := Run(t.Context(), w.deps(), input(t, teamDoc()))
	e, ok := errors.AsType[*Error](err)
	if !ok || e.Step != StepGate || !e.Drift {
		t.Fatalf("err = %v", err)
	}
	want := "SECURITY\talpha\tcomms\t" + mailReader + "," + mailSender + "," + mailSeat + " -> -"
	if !strings.Contains(err.Error(), want) || w.mark() != mark {
		t.Fatalf("refusal %v after %d requests, want the line %q and none", err, w.mark()-mark, want)
	}
}

// go-qa-ci's (a) and (b): a declaration that names an account the roster cannot hold as a mail
// account, here one that is parked, is valid to approve and is refused at apply, on every run, with
// the account and the reason named and nothing written. The approval is the owner's and is not
// withdrawn by the refusal; the account is what must change.
func TestAnApprovedCommsNamingAParkedAccountIsRefusedAtApplyEveryTime(t *testing.T) {
	w := newWorld(t)
	doc := teamDoc()
	docTeam(doc)["comms"] = map[string]any{"reader": mailReader, "sender": mailSender, "room_seat": mailSeat}
	in := input(t, doc)
	w.approve(t, in)
	f := commsFile(true)
	parked := f.Members[mailSender]
	parked.State = MemberParked
	f.Members[mailSender] = parked
	for run := 1; run <= 2; run++ {
		_, err := DeriveRoster(f, in.Team, true)
		if err == nil {
			t.Fatalf("run %d: a roster naming a parked sender was derived", run)
		}
		if !strings.Contains(err.Error(), "comms") {
			t.Errorf("run %d: the refusal does not name the comms rule: %v", run, err)
		}
	}
}

// Plan 00024 Task 1.10: apply says that an approved comms it refuses is not applied, and why, so a
// refused declaration is never read as live. A team that declares none is refused as before.
func TestARefusedRosterOfATeamWithCommsSaysNotApplied(t *testing.T) {
	team := input(t, teamDoc()).Team
	team.Comms = proto.Comms{Reader: mailReader, Sender: mailSender, RoomSeat: mailSeat}
	_, cause := DeriveRoster(commsFile(false), team, true)
	if cause == nil {
		t.Fatal("the roster was derived")
	}
	err := refusedRoster(StepGate, team, cause)
	e, ok := errors.AsType[*Error](err)
	if !ok || !e.Drift || !errors.Is(err, cause) {
		t.Fatalf("err = %v, want drift wrapping the cause", err)
	}
	if want := "comms is approved, not applied: refused at apply, "; !strings.Contains(err.Error(), want) {
		t.Errorf("%q does not contain %q", err, want)
	}

	plain := input(t, teamDoc()).Team
	if got := refusedRoster(StepGate, plain, cause); strings.Contains(got.Error(), "not applied") {
		t.Errorf("a team with no comms is refused with %q", got)
	}
}
