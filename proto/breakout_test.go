package proto

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

// Plan 00028 Task 1.1: a breakout room is a room kind of its own whose members come from a stored
// list: the team's coordinator and the invitees, every one named by the team's own records. The
// spec never grants a role: a member holds what the roster already gives it, and no more.

const breakoutHeadline = "Settle the invoice question"

func breakoutSpec(t *testing.T, invitees ...string) RoomSpec {
	t.Helper()
	spec, err := BreakoutSpec(testServer, testRoster(t), "!bk:"+testServer, "!main:"+testServer, breakoutHeadline, invitees)
	if err != nil {
		t.Fatalf("BreakoutSpec: %v", err)
	}
	return spec
}

// breakoutField is v's member key, which a spec must carry.
func breakoutField(t *testing.T, v Value, key string) Value {
	t.Helper()
	got, found := v.Get(key)
	if !found {
		t.Fatalf("no %q in %s", key, v.Compact())
	}
	return got
}

// breakoutState is the content of the spec's state event of type typ, which a spec must carry.
func breakoutState(t *testing.T, spec RoomSpec, typ string) Value {
	t.Helper()
	for _, ev := range spec.State {
		if ev.Type == typ {
			return ev.Content
		}
	}
	t.Fatalf("no %s state in the spec", typ)
	return Value{}
}

func TestABreakoutRoomListsTheCoordinatorAndTheInvitees(t *testing.T) {
	spec := breakoutSpec(t, aliceID, workerID)
	if spec.Purpose != PurposeBreakout || spec.RoomID != "!bk:"+testServer || spec.RoomVersion != RoomVersion {
		t.Fatalf("spec is %q %q %q", spec.Purpose, spec.RoomID, spec.RoomVersion)
	}
	want := sortedUnion([]string{coordID, aliceID, workerID}, nil)
	if !slices.Equal(spec.Members, want) {
		t.Errorf("members %v, want the coordinator and the invitees %v", spec.Members, want)
	}
	if !slices.Equal(spec.Invite, want) {
		t.Errorf("invite %v, want %v", spec.Invite, want)
	}
}

func TestABreakoutRoomNamingItsCoordinatorAmongTheInviteesHoldsItOnce(t *testing.T) {
	spec := breakoutSpec(t, coordID, aliceID)
	if len(spec.Members) != 2 || spec.Members[0] == spec.Members[1] {
		t.Errorf("members %v hold the coordinator twice or miss one", spec.Members)
	}
}

func TestABreakoutRoomIsNoPurposeOfTheTeamsOwnRooms(t *testing.T) {
	if slices.Contains(Purposes(), PurposeBreakout) || HumanPurpose(PurposeBreakout) {
		t.Error("a breakout purpose is in the closed set of the team's own rooms")
	}
}

func TestABreakoutRoomNeverGrantsARole(t *testing.T) {
	spec := breakoutSpec(t, aliceID, workerID)
	power := breakoutState(t, spec, PowerLevelsType)
	for _, m := range breakoutField(t, power, "users").Members() {
		if m.Key == workerID || m.Key == coordID {
			t.Errorf("the agent %s holds a power level of its own in the room", m.Key)
		}
		if m.Val.Int() > humanMainLevel {
			t.Errorf("%s holds level %d, above a human's %d", m.Key, m.Val.Int(), humanMainLevel)
		}
	}
	if def := breakoutField(t, power, "users_default").Int(); def != 0 {
		t.Errorf("users_default %d: an invitee starts above nothing", def)
	}
	for _, key := range []string{"invite", "kick", "ban", "redact", "state_default"} {
		if lvl := breakoutField(t, power, key).Int(); lvl != closedLevel {
			t.Errorf("%s is %d: a member may do what only the admin does", key, lvl)
		}
	}
}

func TestABreakoutRoomIsInviteOnlyAndLinkedToMain(t *testing.T) {
	spec := breakoutSpec(t, aliceID)
	if join := breakoutField(t, breakoutState(t, spec, JoinRulesType), "join_rule").Str(); join != "invite" {
		t.Errorf("join rule %q, want invite: a breakout room is no one's through main", join)
	}
	if name := breakoutField(t, breakoutState(t, spec, nameType), "name").Str(); !strings.Contains(name, breakoutHeadline) {
		t.Errorf("the room name %q does not carry the headline", name)
	}
	if purpose := breakoutField(t, breakoutState(t, spec, LinkType), "purpose").Str(); purpose != PurposeBreakout {
		t.Errorf("link purpose %q, want %q", purpose, PurposeBreakout)
	}
}

func TestABreakoutRoomRefusesWhatTheRecordsDoNotName(t *testing.T) {
	own := testRoster(t)
	for name, id := range map[string]string{
		"an unknown seat": UserID("nobody.9+desk.podman", testServer),
		"a parked seat":   parkedID,
		"the admin":       AdminID(testServer),
		"not a user id":   "alice",
	} {
		_, err := BreakoutSpec(testServer, own, "", "!main:"+testServer, breakoutHeadline, []string{id})
		var e *AdHocInviteError
		if !errors.As(err, &e) || e.ID != id {
			t.Errorf("%s: err = %v, want an AdHocInviteError for %q", name, err, id)
		}
	}
	if _, err := BreakoutSpec(testServer, own, "", "!main:"+testServer, breakoutHeadline, nil); err == nil {
		t.Error("a breakout room with no invitee was made")
	}
}

func TestABreakoutRoomNeedsAHeadlineAndAnOpenCoordinator(t *testing.T) {
	own := testRoster(t)
	for _, headline := range []string{"", " padded ", strings.Repeat("x", 121), "a\nb"} {
		if _, err := BreakoutSpec(testServer, own, "", "!main:"+testServer, headline, []string{aliceID}); err == nil {
			t.Errorf("the headline %q was accepted", headline)
		}
	}
	none := own
	none.Members = map[string]RosterMember{workerID: {Role: RoleWorker}}
	if _, err := BreakoutSpec(testServer, none, "", "!main:"+testServer, breakoutHeadline, []string{aliceID}); err == nil {
		t.Error("a room was made for a team with no open coordinator")
	}
}
