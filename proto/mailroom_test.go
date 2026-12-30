package proto

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

// mailRoomState is a mail room's state as the homeserver holds it: the create event the admin sent
// when it made the room, then the spec's state events, each sent by the admin, built from the real
// room specs so a test cannot drift from what the rooms engine makes.
func mailRoomState(t *testing.T, purpose string) []StateEvent {
	t.Helper()
	r := withComms(testRoster(t))
	ids := allRooms()
	ids.MailIn, ids.MailOut = mailInRoom, mailOutRoom
	spec := specFor(t, Desired(testServer, r, ids, "", ""), purpose)
	state := []StateEvent{{Type: CreateType, Sender: AdminID(testServer), EventID: "$c", Content: Obj(M("room_version", Str(RoomVersion)))}}
	for i, ev := range spec.State {
		ev.Sender, ev.EventID = AdminID(testServer), "$s"+string(rune('a'+i))
		state = append(state, ev)
	}
	return state
}

// with is state with the event of type typ (under key "") replaced by f of it, dropped when f gives
// nil.
func with(state []StateEvent, typ string, f func(StateEvent) *StateEvent) []StateEvent {
	var out []StateEvent
	for _, ev := range state {
		if ev.Type != typ || ev.StateKey != "" {
			out = append(out, ev)
		} else if n := f(ev); n != nil {
			out = append(out, *n)
		}
	}
	return out
}

func mustRefuse(t *testing.T, name string, err error) {
	t.Helper()
	if err == nil {
		t.Errorf("%s: the room was believed", name)
	} else if !errors.Is(err, ErrMailRoom) {
		t.Errorf("%s: error %v, want one that is ErrMailRoom", name, err)
	}
}

// Plan 00024 Task 1.12: a mail account is told its room by its bundle, which is only a name. It
// believes the room after these checks and not before: the admin made it, the admin set its power
// levels, the account has the level the design gives it, and the room says it is the kind and the
// team the bundle names. A room that fails any check is refused, with no fallback.
func TestARoomTheAdminMadeIsBelievedByItsOwnAccount(t *testing.T) {
	for _, c := range []struct{ purpose, self string }{
		{PurposeMailIn, workerID}, {PurposeMailOut, lxcWorkerID},
	} {
		if err := CheckMailRoom(mailRoomState(t, c.purpose), testServer, "myteam", c.self, c.purpose); err != nil {
			t.Errorf("%s as %s: %v", c.purpose, c.self, err)
		}
	}
}

func TestARoomNotMadeByTheAdminIsRefused(t *testing.T) {
	other := UserID("someone.9+desk.podman", testServer)
	byOther := func(e StateEvent) *StateEvent { e.Sender = other; return &e }
	gone := func(StateEvent) *StateEvent { return nil }
	for name, mutate := range map[string]func([]StateEvent) []StateEvent{
		"no create event":             func(s []StateEvent) []StateEvent { return with(s, CreateType, gone) },
		"a create event from another": func(s []StateEvent) []StateEvent { return with(s, CreateType, byOther) },
		"no power levels":             func(s []StateEvent) []StateEvent { return with(s, PowerLevelsType, gone) },
		"power levels from another":   func(s []StateEvent) []StateEvent { return with(s, PowerLevelsType, byOther) },
		"no link":                     func(s []StateEvent) []StateEvent { return with(s, LinkType, gone) },
		"a link from another":         func(s []StateEvent) []StateEvent { return with(s, LinkType, byOther) },
	} {
		mustRefuse(t, name, CheckMailRoom(mutate(mailRoomState(t, PurposeMailIn)), testServer, "myteam", workerID, PurposeMailIn))
	}
}

// A power-levels event under another state key is not the room's, and is ignored.
func TestAPowerLevelEventUnderAnotherKeyIsNotTheRoomsOwn(t *testing.T) {
	s := mailRoomState(t, PurposeMailIn)
	for i := range s {
		if s[i].Type == PowerLevelsType {
			s[i].StateKey = "x"
		}
	}
	mustRefuse(t, "power levels under another key", CheckMailRoom(s, testServer, "myteam", workerID, PurposeMailIn))
}

func TestAnAccountAtAnotherLevelThanTheDesignGivesItIsRefused(t *testing.T) {
	setLevel := func(t *testing.T, user string, level int64) func([]StateEvent) []StateEvent {
		t.Helper()
		return func(s []StateEvent) []StateEvent {
			return with(s, PowerLevelsType, func(e StateEvent) *StateEvent {
				users, found := e.Content.Get("users")
				if !found {
					t.Fatal("the power levels have no users")
				}
				e.Content = setKey(e.Content, "users", setKey(users, user, Int(level)))
				return &e
			})
		}
	}
	unlisted := UserID("not.7+desk.podman", testServer)
	for name, c := range map[string]struct {
		purpose, self string
		mutate        func([]StateEvent) []StateEvent
	}{
		"the reader higher":               {PurposeMailIn, workerID, setLevel(t, workerID, 50)},
		"the reader lower":                {PurposeMailIn, workerID, setLevel(t, workerID, 0)},
		"the sender lower":                {PurposeMailOut, lxcWorkerID, setLevel(t, lxcWorkerID, 10)},
		"the sender at admin level":       {PurposeMailOut, lxcWorkerID, setLevel(t, lxcWorkerID, 100)},
		"an account the room never lists": {PurposeMailIn, unlisted, func(s []StateEvent) []StateEvent { return s }},
	} {
		mustRefuse(t, name, CheckMailRoom(c.mutate(mailRoomState(t, c.purpose)), testServer, "myteam", c.self, c.purpose))
	}
}

// A room whose default levels let anyone change state or post is not the room the design makes.
func TestARoomAnyoneCanChangeTheStateOfIsRefused(t *testing.T) {
	for name, c := range map[string]struct {
		key   string
		level int64
	}{
		"state open to all": {"state_default", 0}, "everyone at 50": {"users_default", 50},
	} {
		s := with(mailRoomState(t, PurposeMailIn), PowerLevelsType, func(e StateEvent) *StateEvent {
			e.Content = setKey(e.Content, c.key, Int(c.level))
			return &e
		})
		mustRefuse(t, name, CheckMailRoom(s, testServer, "myteam", workerID, PurposeMailIn))
	}
}

func TestARoomOfAnotherKindOrTeamThanTheBundleNamesIsRefused(t *testing.T) {
	s := mailRoomState(t, PurposeMailIn)
	mustRefuse(t, "the other mail kind", CheckMailRoom(s, testServer, "myteam", workerID, PurposeMailOut))
	mustRefuse(t, "another team", CheckMailRoom(s, testServer, "beta", workerID, PurposeMailIn))
	for _, kind := range []string{"", PurposeMain, PurposeReports} {
		mustRefuse(t, "kind "+kind, CheckMailRoom(s, testServer, "myteam", workerID, kind))
	}
}

// Task 1.12's audit: one case per failed check that no case above reaches. Each is a room that has
// every event from the admin and breaks one thing: an event that is repeated (the check wants a
// single one, so a second from anyone is refused), a field that is missing or of the wrong kind in
// the power levels or the link. A check that could not reach a verdict is a refusal.
func TestARoomWithARepeatedOrMalformedEventIsRefused(t *testing.T) {
	other := UserID("someone.9+desk.podman", testServer)
	repeat := func(typ string, sender string) func([]StateEvent) []StateEvent {
		return func(s []StateEvent) []StateEvent {
			for _, ev := range s {
				if ev.Type == typ && ev.StateKey == "" {
					ev.Sender, ev.EventID = sender, "$again"
					return append(slices.Clone(s), ev)
				}
			}
			t.Fatalf("the state has no %s event", typ)
			return s
		}
	}
	inPower := func(f func(Value) Value) func([]StateEvent) []StateEvent {
		return func(s []StateEvent) []StateEvent {
			return with(s, PowerLevelsType, func(e StateEvent) *StateEvent { e.Content = f(e.Content); return &e })
		}
	}
	inLink := func(f func(Value) Value) func([]StateEvent) []StateEvent {
		return func(s []StateEvent) []StateEvent {
			return with(s, LinkType, func(e StateEvent) *StateEvent { e.Content = f(e.Content); return &e })
		}
	}
	setSelf := func(val Value) func(Value) Value {
		return func(c Value) Value {
			users, found := c.Get("users")
			if !found {
				t.Fatal("the power levels have no users")
			}
			return setKey(c, "users", setKey(users, workerID, val))
		}
	}
	for name, mutate := range map[string]func([]StateEvent) []StateEvent{
		"a second create event from the admin": repeat(CreateType, AdminID(testServer)),
		"a second create event from another":   repeat(CreateType, other),
		"a second power levels event":          repeat(PowerLevelsType, AdminID(testServer)),
		"a second link event":                  repeat(LinkType, AdminID(testServer)),
		"no users_default":                     inPower(func(c Value) Value { return dropKey(c, "users_default") }),
		"users_default a string":               inPower(func(c Value) Value { return setKey(c, "users_default", Str("0")) }),
		"no users":                             inPower(func(c Value) Value { return dropKey(c, "users") }),
		"users not an object":                  inPower(func(c Value) Value { return setKey(c, "users", Str("x")) }),
		"the account's level a string":         inPower(setSelf(Str("50"))),
		"the link has no purpose":              inLink(func(c Value) Value { return dropKey(c, "purpose") }),
		"the link's purpose is not a string":   inLink(func(c Value) Value { return setKey(c, "purpose", Int(1)) }),
		"the link has no team":                 inLink(func(c Value) Value { return dropKey(c, "team") }),
		"the link's team is not a string":      inLink(func(c Value) Value { return setKey(c, "team", Int(1)) }),
	} {
		err := CheckMailRoom(mutate(mailRoomState(t, PurposeMailIn)), testServer, "myteam", workerID, PurposeMailIn)
		mustRefuse(t, name, err)
		if err != nil && !strings.Contains(err.Error(), mailRoomAuditReasons[name]) {
			t.Errorf("%s: refused for another reason: %v, want one naming %q", name, err, mailRoomAuditReasons[name])
		}
	}
}

// mailRoomAuditReasons is the part of the refusal each case of the audit must name, so a room
// refused by some other check cannot stand for the one under test.
var mailRoomAuditReasons = map[string]string{
	"a second create event from the admin": "create event",
	"a second create event from another":   "create event",
	"a second power levels event":          "power levels",
	"a second link event":                  "link event",
	"no users_default":                     "users_default",
	"no users":                             "list no users",
	// A malformed field of the power levels is stopped by the invariants check before the later
	// checks read it, so these three are refused there, and that is the reason they must name.
	"users_default a string":             "break the design's invariants",
	"users not an object":                "break the design's invariants",
	"the account's level a string":       "break the design's invariants",
	"the link has no purpose":            "does not say it is",
	"the link's purpose is not a string": "does not say it is",
	"the link has no team":               "does not name team",
	"the link's team is not a string":    "does not name team",
}

// The levels check that runs after the invariants is held on its own, called directly so the
// invariants cannot stop an input first: a users_default that is not the integer 0, a users list
// that is not an object, an account listed with a level that is not an integer, and one missing or
// at another level, are each refused by it. Without this the three kind checks in it would be
// reachable by no input of CheckMailRoom (the invariants refuse those shapes before it) and so held
// by nothing.
func TestTheMailRoomLevelsCheckHoldsOnItsOwn(t *testing.T) {
	base := func() Value {
		return Obj(M("users_default", Int(0)), M("users", Obj(M(workerID, Int(agentReportsLevel)))))
	}
	if err := checkMailRoomLevels(base(), workerID, agentReportsLevel); err != nil {
		t.Fatalf("the levels of a room the design makes: %v", err)
	}
	for name, c := range map[string]struct {
		content Value
		reason  string
	}{
		"users_default a string": {setKey(base(), "users_default", Str("0")), "users_default"},
		"users_default empty":    {setKey(base(), "users_default", Str("")), "users_default"},
		"no users_default":       {dropKey(base(), "users_default"), "users_default"},
		"users_default not 0":    {setKey(base(), "users_default", Int(5)), "users_default"},
		"no users":               {dropKey(base(), "users"), "list no users"},
		"users not an object":    {setKey(base(), "users", Str("x")), "list no users"},
		"the account's level a string": {
			setKey(base(), "users", Obj(M(workerID, Str("50")))), "is not at level",
		},
		"the account unlisted":   {setKey(base(), "users", Obj()), "is not at level"},
		"the account at another": {setKey(base(), "users", Obj(M(workerID, Int(1)))), "is not at level"},
	} {
		err := checkMailRoomLevels(c.content, workerID, agentReportsLevel)
		mustRefuse(t, name, err)
		if err != nil && !strings.Contains(err.Error(), c.reason) {
			t.Errorf("%s: refused for another reason: %v, want one naming %q", name, err, c.reason)
		}
	}
}

// The check does not stand in for the mirror: MirrorOf takes only the admin's, so a room the check
// believes still has to hold a fresh one.
func TestACheckedRoomStillNeedsTheAdminsMirror(t *testing.T) {
	s := mailRoomState(t, PurposeMailOut)
	if err := CheckMailRoom(s, testServer, "myteam", lxcWorkerID, PurposeMailOut); err != nil {
		t.Fatal(err)
	}
	if _, err := MirrorOf(s, testServer, mirrorNow, MirrorBoundMS); !errors.Is(err, ErrNoMirror) {
		t.Fatalf("a room with no mirror read as %v, want absent", err)
	}
	s = append(slices.Clone(s), adminMirror(t, withComms(testRoster(t)), mirrorNow))
	if _, err := MirrorOf(s, testServer, mirrorNow, MirrorBoundMS); err != nil {
		t.Fatalf("a room with the admin's fresh mirror: %v", err)
	}
}
