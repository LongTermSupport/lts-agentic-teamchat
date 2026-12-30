package proto

import (
	"errors"
	"testing"
)

func otherTeamRoster() Roster {
	return Roster{
		Team:   "otherteam",
		Humans: []string{UserID("bob", testServer)},
		Members: map[string]RosterMember{
			UserID("other.1+desk.podman", testServer):     {Role: RoleWorker},
			UserID("other.2+desk.podman", testServer):     {Role: RoleWorker, Parked: true},
			UserID("other.coord+desk.podman", testServer): {Role: RoleCoordinator},
		},
	}
}

func TestAdHocInviteesAcceptsOwnAndOtherTeamRecords(t *testing.T) {
	own := testRoster(t)
	other := otherTeamRoster()
	want := []string{aliceID, workerID, UserID("bob", testServer), UserID("other.1+desk.podman", testServer)}
	got, err := CheckAdHocInvitees(testServer, own, []Roster{other}, want)
	if err != nil {
		t.Fatalf("CheckAdHocInvitees: %v", err)
	}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestAdHocInviteesRefusals(t *testing.T) {
	own := testRoster(t)
	other := otherTeamRoster()
	cases := map[string]string{
		"unknown seat":          UserID("nobody.9+desk.podman", testServer),
		"parked seat":           UserID("other.2+desk.podman", testServer),
		"the admin":             AdminID(testServer),
		"not a user id":         "alice",
		"other team, no roster": UserID("third.1+desk.podman", testServer),
	}
	for name, id := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := CheckAdHocInvitees(testServer, own, []Roster{other}, []string{id})
			var e *AdHocInviteError
			if !errors.As(err, &e) || e.ID != id {
				t.Fatalf("err = %v, want AdHocInviteError for %q", err, id)
			}
		})
	}
}

func TestAdHocInviteesRefusesNoneAndDuplicates(t *testing.T) {
	own := testRoster(t)
	if _, err := CheckAdHocInvitees(testServer, own, nil, nil); err == nil {
		t.Fatal("an empty invitation passed")
	}
	if _, err := CheckAdHocInvitees(testServer, own, nil, []string{aliceID, aliceID}); err == nil {
		t.Fatal("a duplicated invitee passed")
	}
}

func TestAdHocInviteeIsNotTreatedAsOwnMember(t *testing.T) {
	own := testRoster(t)
	other := otherTeamRoster()
	id := UserID("other.1+desk.podman", testServer)
	if own.Sender(id, testServer) != SenderNone {
		t.Fatalf("an other-team seat has a class in the opening team's roster")
	}
	if _, err := CheckAdHocInvitees(testServer, own, []Roster{other}, []string{id}); err != nil {
		t.Fatalf("cross-team seat refused: %v", err)
	}
}
