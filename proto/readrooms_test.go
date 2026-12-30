package proto

import (
	"maps"
	"slices"
	"testing"
)

// The rooms a seat is delivered from are data, one list for each kind of seat, so the sync and the
// judge read the same answer (Plan 00024 Task 1.6): an ordinary seat reads the team's rooms, a
// mail account its one room, and the room seat mail-in and meta only, never main.
func TestReadPurposesNameTheRoomsEachKindOfSeatReads(t *testing.T) {
	for name, tc := range map[string]struct {
		kind string
		want []string
	}{
		"an ordinary seat":     {"", Purposes()},
		"the reader account":   {PurposeMailIn, []string{PurposeMailIn}},
		"the sender account":   {PurposeMailOut, []string{PurposeMailOut}},
		"the room seat":        {KindRoomSeat, []string{PurposeMailIn, PurposeMeta}},
		"a kind nobody knows":  {"mail-room", nil},
		"a kind with its case": {"Room-Seat", nil},
	} {
		if got := ReadPurposes(tc.kind); !slices.Equal(got, tc.want) {
			t.Errorf("%s: reads %v, want %v", name, got, tc.want)
		}
	}
}

// Comms.KindOf names each declared account by its role in the roster and every other member an
// ordinary seat; an account named in two roles is the roster's refusal, held below.
func TestKindOfNamesEachAccountByItsRole(t *testing.T) {
	r := withComms(testRoster(t))
	for name, tc := range map[string]struct{ user, want string }{
		"the reader":      {r.Comms.Reader, PurposeMailIn},
		"the sender":      {r.Comms.Sender, PurposeMailOut},
		"the room seat":   {r.Comms.RoomSeat, KindRoomSeat},
		"the coordinator": {coordID, ""},
		"no one":          {"", ""},
	} {
		if got := r.Comms.KindOf(tc.user); got != tc.want {
			t.Errorf("%s: kind %q, want %q", name, got, tc.want)
		}
	}
	if got := (Comms{}).KindOf(workerID); got != "" {
		t.Errorf("a team that declares nothing: kind %q, want an ordinary seat", got)
	}
}

// A seat is delivered nothing from a room its kind does not read, whatever is posted there and
// whoever posts it: the judge never takes the event as a delivery or a fact. One table over every
// kind of seat (an ordinary worker, the coordinator, the reader, the sender and the room seat, each
// as the judge's Self, taken from the roster the test builds), every purpose outside that kind's
// reads, every account of the roster and the humans and admin as posters, and every kind of post.
func TestASeatIsDeliveredNothingFromARoomItsKindDoesNotRead(t *testing.T) {
	roster := withComms(testRoster(t))
	ordinary := UserID("myrepo.6+desk.podman", testServer)
	members := maps.Clone(roster.Members)
	members[ordinary] = RosterMember{Role: RoleWorker, HumanText: true}
	roster.Members = members
	seats := map[string]struct{ self, kind string }{
		"an ordinary worker": {ordinary, ""},
		"the coordinator":    {coordID, ""},
		"the reader account": {roster.Comms.Reader, PurposeMailIn},
		"the sender account": {roster.Comms.Sender, PurposeMailOut},
		"the room seat":      {roster.Comms.RoomSeat, KindRoomSeat},
	}
	posters := append(slices.Sorted(maps.Keys(roster.Members)), aliceID, adminID)
	posts := map[string]func(to string) string{
		"a text":    func(to string) string { return textContent([]string{to}, "") },
		"a ping":    func(to string) string { return pingContent("review", []string{to}, "", "") },
		"a notice":  func(to string) string { return noticeContent(EventLeft, workerID, []string{to}) },
		"a mention": func(to string) string { return humanContent(mention(to)) },
	}
	for sname, seat := range seats {
		if got := roster.Comms.KindOf(seat.self); got != seat.kind {
			t.Fatalf("%s: the roster says kind %q, the table says %q", sname, got, seat.kind)
		}
		for _, purpose := range AllPurposes() {
			if slices.Contains(ReadPurposes(seat.kind), purpose) {
				continue
			}
			j := judge(t, seat.self, purpose)
			j.Roster = roster
			expectNothingDelivered(t, j, sname+" in "+purpose, posters, posts)
		}
	}
}

// expectNothingDelivered judges every post of every poster for the judge's seat and fails for each
// that is delivered or recorded as a fact.
func expectNothingDelivered(t *testing.T, j Judge, label string, posters []string, posts map[string]func(to string) string) {
	t.Helper()
	for _, poster := range posters {
		for pname, post := range posts {
			v := j.Judge(mustParse(t, event(poster, 0, post(j.Self))))
			if v.Outcome == Deliver || v.Outcome == Fact {
				t.Errorf("%s (%s) judging %s by %s: %+v, want nothing delivered", label, j.Self, pname, poster, v)
			}
		}
	}
}

// An account the roster names in two comms roles is refused where the roster is decoded, which is
// the path every member verifies main by (A 6.4): the kind of an account is then one answer, never
// the first of two. Held for each pair, on the encoded roster a member reads.
func TestARosterNamingOneAccountInTwoCommsRolesIsRefusedWhenDecoded(t *testing.T) {
	base := withComms(testRoster(t))
	if _, err := DecodeRoster(base.Encode(), testServer, testTeam, mainRoom); err != nil {
		t.Fatalf("the valid declaration: %v", err)
	}
	for name, mutate := range map[string]func(*Roster){
		"the reader is also the sender":    func(x *Roster) { x.Comms.Sender = x.Comms.Reader },
		"the reader is also the room seat": func(x *Roster) { x.Comms.RoomSeat = x.Comms.Reader },
		"the sender is also the room seat": func(x *Roster) { x.Comms.RoomSeat = x.Comms.Sender },
	} {
		bad := base
		mutate(&bad)
		if _, err := DecodeRoster(bad.Encode(), testServer, testTeam, mainRoom); err == nil || rosterRule(err) != "comms" {
			t.Errorf("%s: decoded as %v, want the comms rule", name, err)
		}
	}
}
