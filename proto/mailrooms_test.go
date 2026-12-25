package proto

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"testing"
)

var (
	mailInRoom  = "!" + strings.Repeat("I", 43)
	mailOutRoom = "!" + strings.Repeat("O", 43)
	// roomSeatID is the seat that reads the proxy's short strings in mail-in.
	roomSeatID = UserID("myrepo.5+desk.podman", testServer)
)

func withMailRooms(r Roster) Roster {
	r.Rooms.MailIn = mailInRoom
	r.Rooms.MailOut = mailOutRoom
	return r
}

// Plan 00024 Task 1.2: a team record written before the mail rooms has none and encodes none; one
// with them round-trips, and each is a room of its own purpose.
func TestRosterMailRoomsAreOptional(t *testing.T) {
	r := testRoster(t)
	wire := string(r.Encode().Compact())
	if r.Rooms.MailIn != "" || r.Rooms.MailOut != "" || strings.Contains(wire, "mail") {
		t.Fatalf("a record without mail rooms: %+v %s", r.Rooms, wire)
	}
	back, err := DecodeRoster(withComms(r).Encode(), testServer, testTeam, mainRoom)
	if err != nil || back.Rooms.MailIn != mailInRoom || back.Rooms.MailOut != mailOutRoom {
		t.Fatalf("a record with mail rooms: %v %+v", err, back.Rooms)
	}
	if back.Rooms.ID(PurposeMailIn) != mailInRoom || back.Rooms.ID(PurposeMailOut) != mailOutRoom {
		t.Fatalf("the rooms by purpose: %q %q", back.Rooms.ID(PurposeMailIn), back.Rooms.ID(PurposeMailOut))
	}
}

// A mail room is a room of its own: not main, not a side room, not the other mail room, and a
// room ID by grammar; a team has both mail rooms or neither (a half is a record that cannot work).
func TestRosterMailRoomsAreDistinctAndPaired(t *testing.T) {
	r := testRoster(t)
	cases := map[string]func(*Roster){
		"in is main":        func(x *Roster) { *x = withComms(*x); x.Rooms.MailIn = mainRoom },
		"in is reports":     func(x *Roster) { *x = withComms(*x); x.Rooms.MailIn = reportsRoom },
		"out is questions":  func(x *Roster) { *x = withComms(*x); x.Rooms.MailOut = questionsRoom },
		"out is meta":       func(x *Roster) { *x = withComms(*x); x.Rooms.Meta = metaRoom; x.Rooms.MailOut = metaRoom },
		"in is out":         func(x *Roster) { *x = withComms(*x); x.Rooms.MailOut = mailInRoom },
		"in is not a room":  func(x *Roster) { *x = withComms(*x); x.Rooms.MailIn = "!short" },
		"only in":           func(x *Roster) { x.Rooms.MailIn = mailInRoom },
		"only out":          func(x *Roster) { x.Rooms.MailOut = mailOutRoom },
		"out is not a room": func(x *Roster) { *x = withComms(*x); x.Rooms.MailOut = "not a room" },
	}
	for name, mutate := range cases {
		bad := r
		mutate(&bad)
		if err := bad.Validate(testServer, testTeam, mainRoom); rosterRule(err) != "rooms" {
			t.Errorf("%s: %v", name, err)
		}
	}
	if err := withComms(r).Validate(testServer, testTeam, mainRoom); err != nil {
		t.Fatalf("a valid pair: %v", err)
	}
}

// A reader from before the mail rooms reads a roster that carries them: its `rooms` section names
// reports and questions and takes the rest as it takes meta's absence, so the two new keys are not
// a refusal. The decode below is that reader's: the keys are present and the three it knows are read.
func TestAnOlderReaderIgnoresTheMailRoomKeys(t *testing.T) {
	r := withMailRooms(testRoster(t))
	rooms := r.Rooms.Encode()
	for _, key := range []string{"mail_in", "mail_out"} {
		if _, ok := rooms.Get(key); !ok {
			t.Fatalf("the rooms section carries no %q: %s", key, rooms.Compact())
		}
	}
	for _, key := range []string{"reports", "questions"} {
		if _, ok := rooms.Get(key); !ok {
			t.Fatalf("the rooms section lost %q", key)
		}
	}
}

// The room engine rebuilds the roster's rooms from the rooms that exist, so a mail room that exists
// must be carried into the roster it writes: a re-encode that dropped it would silently remove the
// channel from the team. A team with none has the roster bytes it always had.
func TestDesiredKeepsTheMailRoomsThatExist(t *testing.T) {
	ids := allRooms()
	ids.MailIn, ids.MailOut = mailInRoom, mailOutRoom
	roster := stateOf(t, specFor(t, Desired(testServer, testRoster(t), ids, "", ""), PurposeMain), RosterType)
	want := testRoster(t)
	want.Rooms = SideRooms{Reports: reportsRoom, Questions: questionsRoom, Meta: metaRoom, MailIn: mailInRoom, MailOut: mailOutRoom}
	if !roster.Equal(want.Encode()) {
		t.Fatalf("the roster in main lost the mail rooms: %s", roster.Compact())
	}
	if ids.Slot(PurposeMailIn) == nil || *ids.Slot(PurposeMailIn) != mailInRoom || *ids.Slot(PurposeMailOut) != mailOutRoom {
		t.Fatalf("the slots of the mail rooms: %v %v", ids.Slot(PurposeMailIn), ids.Slot(PurposeMailOut))
	}
	if got := ids.Known(); len(got) != 6 {
		t.Fatalf("the rooms that exist: %v", got)
	}
}

// A team declares the channel with a roster `comms` key naming its two accounts, the reader and the
// sender: ordinary workers in the members list, so a reader from before the key sees plain workers
// with authority none and ignores the key. The key and the two rooms go together: a record with one
// and not the other cannot work.
func withComms(r Roster) Roster {
	r = withMailRooms(r)
	members := maps.Clone(r.Members)
	members[roomSeatID] = RosterMember{Role: RoleWorker, HumanText: true}
	r.Members = members
	r.Comms = Comms{Reader: workerID, Sender: lxcWorkerID, RoomSeat: roomSeatID}
	return r
}

func TestRosterCommsRoundTripsAndIsAbsentByDefault(t *testing.T) {
	r := testRoster(t)
	if r.Comms.set() || strings.Contains(string(r.Encode().Compact()), "comms") {
		t.Fatalf("a record without comms: %+v", r.Comms)
	}
	back, err := DecodeRoster(withComms(r).Encode(), testServer, testTeam, mainRoom)
	if err != nil || back.Comms.Reader != workerID || back.Comms.Sender != lxcWorkerID {
		t.Fatalf("a record with comms: %v %+v", err, back.Comms)
	}
	if got, ok := withComms(r).Encode().Get("comms"); !ok || !got.Equal(Comms{Reader: workerID, Sender: lxcWorkerID, RoomSeat: roomSeatID}.Encode()) {
		t.Fatalf("the key as written: %s", got.Compact())
	}
}

// Plan 00024 Task 1.2: the reader, the sender and the room seat are ordinary workers of the
// members list. No role was added for them, so a reader from before the comms key (which knows only
// the coordinator and the rest) shows each as a worker whose entry carries authority none, and the
// corpus of envelopes, which has no such role, does not change.
func TestTheCommsAccountsAreOrdinaryWorkersWithAuthorityNone(t *testing.T) {
	back, err := DecodeRoster(withComms(testRoster(t)).Encode(), testServer, testTeam, mainRoom)
	if err != nil {
		t.Fatal(err)
	}
	for name, id := range map[string]string{"reader": back.Comms.Reader, "sender": back.Comms.Sender, "room seat": back.Comms.RoomSeat} {
		member, ok := back.Members[id]
		if !ok {
			t.Fatalf("the %s is no member of the roster", name)
		}
		if member.Role != RoleWorker {
			t.Errorf("the %s has role %q: no role of its own may be added for it", name, member.Role)
		}
		e := peerEntry()
		e.Copy = nil
		e.From, e.Role = envWorker, member.Role
		wantLines(t, name, mustLines(t, e)[9:10], "authority: "+AuthorityPeer)
	}
}

func TestRosterCommsRefusesWhatCannotWork(t *testing.T) {
	r := testRoster(t)
	cases := map[string]func(*Roster){
		"comms without the rooms":     func(x *Roster) { x.Comms = Comms{Reader: workerID, Sender: lxcWorkerID, RoomSeat: roomSeatID} },
		"the rooms without comms":     func(x *Roster) { *x = withMailRooms(*x) },
		"no sender":                   func(x *Roster) { *x = withComms(*x); x.Comms.Sender = "" },
		"no reader":                   func(x *Roster) { *x = withComms(*x); x.Comms.Reader = "" },
		"one account for both":        func(x *Roster) { *x = withComms(*x); x.Comms.Sender = workerID },
		"the reader is no member":     func(x *Roster) { *x = withComms(*x); x.Comms.Reader = "@nobody:" + testServer },
		"the sender is no member":     func(x *Roster) { *x = withComms(*x); x.Comms.Sender = "@nobody:" + testServer },
		"the reader coordinates":      func(x *Roster) { *x = withComms(*x); x.Comms.Reader = coordID },
		"the sender coordinates":      func(x *Roster) { *x = withComms(*x); x.Comms.Sender = coordID },
		"the reader is a probe":       func(x *Roster) { *x = withComms(*x); x.Comms.Reader = probeID },
		"the reader is parked":        func(x *Roster) { *x = withComms(*x); x.Comms.Reader = parkedID },
		"the sender is a probe":       func(x *Roster) { *x = withComms(*x); x.Comms.Sender = probeID },
		"the reader is the sender":    func(x *Roster) { *x = withComms(*x); x.Comms.Reader = lxcWorkerID },
		"no room seat":                func(x *Roster) { *x = withComms(*x); x.Comms.RoomSeat = "" },
		"the room seat is no member":  func(x *Roster) { *x = withComms(*x); x.Comms.RoomSeat = "@nobody:" + testServer },
		"the room seat coordinates":   func(x *Roster) { *x = withComms(*x); x.Comms.RoomSeat = coordID },
		"the room seat is parked":     func(x *Roster) { *x = withComms(*x); x.Comms.RoomSeat = parkedID },
		"the room seat is the reader": func(x *Roster) { *x = withComms(*x); x.Comms.RoomSeat = workerID },
		"the room seat is the sender": func(x *Roster) { *x = withComms(*x); x.Comms.RoomSeat = lxcWorkerID },
		"the reader is a failover standby": func(x *Roster) {
			*x = withComms(*x)
			x.Failover = Failover{Primary: coordID, Standbys: []string{x.Comms.Reader}}
		},
		// The fixture's sender is an LXC worker, which the failover rule refuses as a standby before
		// the comms rule is reached, so there is no valid failover roster to put it in.
		"the room seat is a failover standby": func(x *Roster) {
			*x = withComms(*x)
			x.Failover = Failover{Primary: coordID, Standbys: []string{x.Comms.RoomSeat}}
		},
	}
	for name, mutate := range cases {
		bad := r
		mutate(&bad)
		if err := bad.Validate(testServer, testTeam, mainRoom); rosterRule(err) != "comms" && rosterRule(err) != "rooms" {
			t.Errorf("%s: %v", name, err)
		}
	}
	if err := withComms(r).Validate(testServer, testTeam, mainRoom); err != nil {
		t.Fatalf("a valid declaration: %v", err)
	}
}

// postsAs is whether user can post a message in the room whose power levels are power: their level
// (their own entry, else users_default) is at least the level messages need.
func postsAs(t *testing.T, power Value, user string) bool {
	t.Helper()
	var p struct {
		Users        map[string]int `json:"users"`
		UsersDefault int            `json:"users_default"`
		StateDefault int            `json:"state_default"`
		Events       map[string]int `json:"events"`
	}
	if err := json.Unmarshal(power.Compact(), &p); err != nil {
		t.Fatalf("power levels %s: %v", power.Compact(), err)
	}
	level, ok := p.Users[user]
	if !ok {
		level = p.UsersDefault
	}
	need, ok := p.Events[MessageType]
	if !ok {
		t.Fatalf("no level for messages in %s", power.Compact())
	}
	if p.StateDefault != 100 || level >= 100 {
		t.Fatalf("a state event is not held by the admin alone: %s", power.Compact())
	}
	return level >= need
}

// Plan 00024 ROOMS-DESIGN: a team that declares the channel gets the two comms rooms after the four
// it has, and its roster is written only once all six exist.
func TestDesiredMakesTheMailRoomsAfterTheFourAndHoldsTheRosterForThem(t *testing.T) {
	r := testRoster(t)
	r.Comms = Comms{Reader: workerID, Sender: lxcWorkerID, RoomSeat: roomSeatID}
	specs := Desired(testServer, r, allRooms(), "", "")
	in := specFor(t, specs, PurposeMailIn)
	if in.RoomID != "" || len(specs) != 5 {
		t.Fatalf("after the four: mail-in is %q of %d specs", in.RoomID, len(specs))
	}
	if hasState(specFor(t, specs, PurposeMain), RosterType) {
		t.Fatal("the roster was written before the mail rooms exist")
	}
	ids := allRooms()
	ids.MailIn = mailInRoom
	specs = Desired(testServer, r, ids, "", "")
	if out := specFor(t, specs, PurposeMailOut); out.RoomID != "" || len(specs) != 6 {
		t.Fatalf("after mail-in: mail-out is %q of %d specs", out.RoomID, len(specs))
	}
	ids.MailOut = mailOutRoom
	specs = Desired(testServer, r, ids, "", "")
	if !hasState(specFor(t, specs, PurposeMain), RosterType) {
		t.Fatal("the roster was not written with all six rooms")
	}
	if specFor(t, specs, PurposeMain).Invite == nil {
		t.Fatal("no invites once the roster exists")
	}
}

func TestTheMailRoomsMembershipAndWhoPosts(t *testing.T) {
	r := testRoster(t)
	r.Comms = Comms{Reader: workerID, Sender: lxcWorkerID, RoomSeat: roomSeatID}
	ids := allRooms()
	ids.MailIn, ids.MailOut = mailInRoom, mailOutRoom
	specs := Desired(testServer, r, ids, "", "")
	in, out := specFor(t, specs, PurposeMailIn), specFor(t, specs, PurposeMailOut)
	wantIn := []string{aliceID, workerID, roomSeatID}
	wantOut := []string{aliceID, coordID, lxcWorkerID}
	slices.Sort(wantIn)
	slices.Sort(wantOut)
	if !slices.Equal(in.Members, wantIn) || !slices.Equal(in.Invite, wantIn) {
		t.Errorf("mail-in members %v invite %v, want %v: the reader and the humans, never the coordinator", in.Members, in.Invite, wantIn)
	}
	if !slices.Equal(out.Members, wantOut) || !slices.Equal(out.Invite, wantOut) {
		t.Errorf("mail-out members %v invite %v, want %v: the coordinator, the sender and the humans, never the reader", out.Members, out.Invite, wantOut)
	}
	for _, room := range []RoomSpec{in, out} {
		if got := string(stateOf(t, room, JoinRulesType).Compact()); got != `{"join_rule":"invite"}` {
			t.Errorf("%s join rule %s", room.Purpose, got)
		}
	}
	inPower, outPower := stateOf(t, in, PowerLevelsType), stateOf(t, out, PowerLevelsType)
	everyone := []string{aliceID, coordID, workerID, lxcWorkerID, roomSeatID, probeID, parkedID, AdminID(testServer), "@stranger:" + testServer}
	for _, user := range everyone {
		if got, want := postsAs(t, inPower, user), user == workerID; got != want {
			t.Errorf("mail-in: %s posts = %v, want %v (only the reader)", user, got, want)
		}
		if got, want := postsAs(t, outPower, user), slices.Contains(wantOut, user); got != want {
			t.Errorf("mail-out: %s posts = %v, want %v (the coordinator, the sender and the humans)", user, got, want)
		}
	}
}

// The room seat reads attacker-steered strings, so it is a path to the coordinator and is bounded
// by membership: it is in mail-in, main and meta, and not in reports (which the coordinator and
// the humans read), questions or mail-out. Main it cannot leave, since every member is in it, and
// meta it needs for its receipts; what it may say in either is the member kit's command rule, not a
// room's membership.
func TestTheRoomSeatIsInMailInAndMainAndNoOtherRoom(t *testing.T) {
	r := withComms(testRoster(t))
	r.Rooms = SideRooms{}
	ids := allRooms()
	ids.MailIn, ids.MailOut = mailInRoom, mailOutRoom
	specs := Desired(testServer, r, ids, "", "")
	for purpose, want := range map[string]bool{
		PurposeMailIn: true, PurposeMailOut: false, PurposeQuestions: false, PurposeMain: true,
		PurposeReports: false,
		// A member sends its receipts to meta only once it has joined it (teamsync sendOwed), so the
		// seat is there: without it its deliveries could not be acknowledged. Receipts are the kit's
		// closed-form content, which is what the kit's command rule must keep the only thing it posts.
		PurposeMeta: true,
	} {
		if got := slices.Contains(specFor(t, specs, purpose).Members, roomSeatID); got != want {
			t.Errorf("the room seat is in %s = %v, want %v", purpose, got, want)
		}
	}
	other := UserID("myrepo.6+desk.podman", testServer)
	r.Members[other] = RosterMember{Role: RoleWorker, HumanText: true}
	if !slices.Contains(specFor(t, Desired(testServer, r, ids, "", ""), PurposeQuestions).Members, other) {
		t.Error("an ordinary worker is no longer in the questions room")
	}
}

// The account that handles outside mail must never write where the coordinator reads, so the
// reader is in mail-in and no other room and the sender in mail-out and no other room: the roster
// lists them as members, and every other room leaves them out (Plan 00024 H2).
func TestTheReaderAndTheSenderAreInNoRoomButTheirOwn(t *testing.T) {
	r := withComms(testRoster(t))
	r.Rooms = SideRooms{}
	ids := allRooms()
	ids.MailIn, ids.MailOut = mailInRoom, mailOutRoom
	specs := Desired(testServer, r, ids, "", "")
	for _, c := range []struct{ who, name, only string }{
		{workerID, "reader", PurposeMailIn}, {lxcWorkerID, "sender", PurposeMailOut},
	} {
		for _, s := range specs {
			want := s.Purpose == c.only
			for field, list := range map[string][]string{"members": s.Members, "invites": s.Invite} {
				if slices.Contains(list, c.who) && !want {
					t.Errorf("the %s is among the %s of %s, want only %s", c.name, field, s.Purpose, c.only)
				}
			}
			if got := slices.Contains(s.Members, c.who); got != want {
				t.Errorf("the %s is in %s = %v, want %v", c.name, s.Purpose, got, want)
			}
		}
	}
	// A team that declares no channel is unchanged: its workers are in main and the other rooms.
	plain := Desired(testServer, testRoster(t), allRooms(), "", "")
	if !slices.Contains(specFor(t, plain, PurposeMain).Members, workerID) {
		t.Error("a worker of a team with no comms key left main")
	}
}

// AllPurposes is every purpose a team's rooms can have, the two mail rooms included, so a reader
// that must accept each room a record or a status lists is held to one list, and a room added to
// RoomIDs.Known without it is caught here.
func TestAllPurposesNamesEveryRoomAThatTeamCanHave(t *testing.T) {
	ids := RoomIDs{Main: "!a:x", Reports: "!b:x", Questions: "!c:x", Meta: "!d:x", MailIn: "!e:x", MailOut: "!f:x"}
	var known []string
	for _, room := range ids.Known() {
		known = append(known, room.Purpose)
		if !slices.Contains(AllPurposes(), room.Purpose) {
			t.Errorf("AllPurposes lacks %s, a room a team can have", room.Purpose)
		}
	}
	if len(AllPurposes()) != len(known) {
		t.Errorf("AllPurposes %v is not exactly the rooms a team can have %v", AllPurposes(), known)
	}
	if slices.Contains(Purposes(), PurposeMailIn) {
		t.Error("Purposes, the four rooms every team has, names a mail room")
	}
}
