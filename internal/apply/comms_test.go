package apply

import (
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
