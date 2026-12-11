package proto

import "testing"

// field is v's member key; a missing one fails the test.
func field(t *testing.T, v Value, key string) Value {
	t.Helper()
	got, ok := v.Get(key)
	if !ok {
		t.Fatalf("%s has no %q", v.Compact(), key)
	}
	return got
}

// canPost is whether user may send m.room.message under the power levels content, which names
// every key the question room's levels set.
func canPost(t *testing.T, power Value, user string) bool {
	t.Helper()
	level := field(t, power, "users_default").Int()
	if level2, ok := field(t, power, "users").Get(user); ok {
		level = level2.Int()
	}
	return level >= field(t, field(t, power, "events"), MessageType).Int()
}

func questionsPower(t *testing.T, r Roster) Value {
	t.Helper()
	spec := specFor(t, Desired(testServer, r, allRooms(), "", ""), PurposeQuestions)
	power := stateOf(t, spec, "m.room.power_levels")
	if err := CheckPowerLevels(power, testServer); err != nil {
		t.Fatalf("questions power levels break A 6.4: %v", err)
	}
	return power
}

func withoutCoordinator(t *testing.T) Roster {
	t.Helper()
	r := testRoster(t)
	delete(r.Members, coordID)
	if _, open := r.Coordinator(); open {
		t.Fatal("the fixture still names a coordinator")
	}
	return r
}

// A declared human's right to post in the questions room never drops, whatever the coordinator
// state (issue 127): none named, named, then removed or parked again.
func TestQuestionsRoomHumansAlwaysPost(t *testing.T) {
	parked := testRoster(t)
	parked.Members[coordID] = RosterMember{Role: RoleCoordinator, HumanText: true, Parked: true}

	steps := []struct {
		name        string
		roster      Roster
		coordinator bool
	}{
		{"no coordinator", withoutCoordinator(t), false},
		{"a coordinator named", testRoster(t), true},
		{"the coordinator removed", withoutCoordinator(t), false},
		{"the coordinator parked", parked, false},
	}
	for _, s := range steps {
		power := questionsPower(t, s.roster)
		for _, human := range s.roster.Humans {
			if !canPost(t, power, human) {
				t.Errorf("%s: human %s cannot post", s.name, human)
			}
		}
		if canPost(t, power, workerID) {
			t.Errorf("%s: an agent member can post", s.name)
		}
		if got := canPost(t, power, coordID); got != s.coordinator {
			t.Errorf("%s: the coordinator can post = %v, want %v", s.name, got, s.coordinator)
		}
	}
}

// A human's level never drops between the states, and the level is at or above the message level.
func TestQuestionsRoomHumanLevelNeverDrops(t *testing.T) {
	levels := func(r Roster) (human, message int64) {
		power := questionsPower(t, r)
		return field(t, field(t, power, "users"), aliceID).Int(), field(t, field(t, power, "events"), MessageType).Int()
	}
	hNone, mNone := levels(withoutCoordinator(t))
	hNamed, mNamed := levels(testRoster(t))
	if hNone < hNamed || hNone < mNone || hNamed < mNamed {
		t.Fatalf("human level %d (none) %d (named), message level %d (none) %d (named)", hNone, hNamed, mNone, mNamed)
	}
}
