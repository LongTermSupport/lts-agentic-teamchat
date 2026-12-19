package apply

import "testing"

// Plan 00023 Task 2.1: a nickname the team declares for a seat is written on that seat's roster
// member, from the declaration alone, and a seat with none carries none.
func TestDeriveRosterWritesTheNicknamesTheTeamDeclares(t *testing.T) {
	team := input(t, teamDoc()).Team
	team.Nicknames = map[string]string{other: "Scribe"}
	f := NewRosterFile(alphaID())
	f.Rev, f.Coordinator = 4, coord
	f.Humans["alice"] = Human{State: HumanEnrolled}
	f.Members[coord] = enrolled()
	f.Members[other] = enrolled()
	r, err := DeriveRoster(f, team, true)
	if err != nil {
		t.Fatal(err)
	}
	if got := r.Members[user(other)].Nickname; got != "Scribe" {
		t.Errorf("the named seat's nickname = %q", got)
	}
	if got := r.Members[user(coord)].Nickname; got != "" {
		t.Errorf("a seat with none carries %q", got)
	}
}

// A nickname for a seat that is not on the roster writes nothing and is no error: the label waits
// for its seat.
func TestDeriveRosterIgnoresANicknameForAnAbsentSeat(t *testing.T) {
	team := input(t, teamDoc()).Team
	team.Nicknames = map[string]string{"nobody.9+desk.podman": "Ghost"}
	f := NewRosterFile(alphaID())
	f.Rev, f.Coordinator = 4, coord
	f.Humans["alice"] = Human{State: HumanEnrolled}
	f.Members[coord] = enrolled()
	r, err := DeriveRoster(f, team, true)
	if err != nil {
		t.Fatal(err)
	}
	for id, m := range r.Members {
		if m.Nickname != "" {
			t.Errorf("%s carries %q", id, m.Nickname)
		}
	}
}
