package proto

import "testing"

// Plan 00002 Task 1.9: the questions room's topic names the stand-in and the primary it stands in
// for, so a switch shows in the room, and says nothing more of it when the primary leads.

// standingRoster is testRoster with the worker as the declared standby, leading in the primary's
// place: the roster names it the coordinator and the failover key names the primary.
func standingRoster(t *testing.T) Roster {
	t.Helper()
	r := testRoster(t)
	primary, standby := r.Members[coordID], r.Members[workerID]
	primary.Role, standby.Role = RoleWorker, RoleCoordinator
	r.Members[coordID], r.Members[workerID] = primary, standby
	r.Failover = Failover{Primary: coordID, Standbys: []string{workerID}}
	return r
}

// localpartOf is id's handle on the test server, a failure of the test when it has none.
func localpartOf(t *testing.T, id string) string {
	t.Helper()
	h, ok := Localpart(id, testServer)
	if !ok {
		t.Fatalf("%s has no handle on %s", id, testServer)
	}
	return h
}

func TestTheQuestionsTopicNamesAStandInAndItsPrimary(t *testing.T) {
	standing := standingRoster(t)
	want := `{"topic":"Questions the coordinator ` + localpartOf(t, workerID) + `, standing in for ` +
		localpartOf(t, coordID) + `, could not answer itself. Answer here; the coordinator reads every message in this room."}`
	questions := specFor(t, Desired(testServer, standing, allRooms(), "", ""), PurposeQuestions)
	if got := string(stateOf(t, questions, "m.room.topic").Compact()); got != want {
		t.Fatalf("topic %s\nwant %s", got, want)
	}
}

func TestTheQuestionsTopicOfALeadingPrimaryIsUnchangedByAFailoverKey(t *testing.T) {
	r := testRoster(t)
	plain := specFor(t, Desired(testServer, r, allRooms(), "", ""), PurposeQuestions)
	r.Failover = Failover{Primary: coordID, Standbys: []string{workerID}}
	declared := specFor(t, Desired(testServer, r, allRooms(), "", ""), PurposeQuestions)
	if !stateOf(t, declared, "m.room.topic").Equal(stateOf(t, plain, "m.room.topic")) {
		t.Fatalf("topic %s, want that of a team with no standby", stateOf(t, declared, "m.room.topic").Compact())
	}
}
