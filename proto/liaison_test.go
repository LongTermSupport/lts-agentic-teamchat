package proto

import "testing"

// The liaison is a roster role: at most one live, never without human text, parked ones free.
// (A liaison with no coordinator is refused at apply, D2; a roster that loses its coordinator
// later stays valid, so the team is not made untrusted by it.)
func TestRosterLiaison(t *testing.T) {
	accepted := map[string]func(r *Roster){
		"one liaison": func(r *Roster) {
			r.Members[workerID] = RosterMember{Role: RoleLiaison, HumanText: true}
		},
		"a parked liaison beside a live one": func(r *Roster) {
			r.Members[workerID] = RosterMember{Role: RoleLiaison, HumanText: true}
			r.Members[parkedID] = RosterMember{Role: RoleLiaison, HumanText: true, Parked: true}
		},
		"a liaison with the coordinator parked": func(r *Roster) {
			r.Members[workerID] = RosterMember{Role: RoleLiaison, HumanText: true}
			r.Members[coordID] = RosterMember{Role: RoleCoordinator, HumanText: true, Parked: true}
		},
	}
	for name, edit := range accepted {
		t.Run("accepts "+name, func(t *testing.T) {
			r := testRoster(t)
			edit(&r)
			if err := r.Validate(testServer, testTeam, mainRoom); err != nil {
				t.Fatalf("Validate refused it: %v", err)
			}
		})
	}
	refused := map[string]func(r *Roster){
		"two liaisons": func(r *Roster) {
			r.Members[workerID] = RosterMember{Role: RoleLiaison, HumanText: true}
			r.Members[lxcWorkerID] = RosterMember{Role: RoleLiaison, HumanText: true}
		},
		"a liaison that refuses human text": func(r *Roster) {
			r.Members[workerID] = RosterMember{Role: RoleLiaison}
		},
		"the probe handle as a liaison": func(r *Roster) {
			r.Members[probeID] = RosterMember{Role: RoleLiaison, HumanText: true}
		},
	}
	for name, edit := range refused {
		t.Run("refuses "+name, func(t *testing.T) {
			r := testRoster(t)
			edit(&r)
			if err := r.Validate(testServer, testTeam, mainRoom); err == nil {
				t.Fatal("Validate accepted it")
			}
		})
	}
}

// A liaison is neither a coordinator nor a worker: nothing that asks for either takes it for one,
// and it is not a sender class until its verbs are admitted (Task 1.5).
func TestALiaisonIsNeitherCoordinatorNorWorker(t *testing.T) {
	r := testRoster(t)
	r.Members[workerID] = RosterMember{Role: RoleLiaison, HumanText: true}
	if id, ok := r.Coordinator(); !ok || id != coordID {
		t.Fatalf("Coordinator() = %q, %v", id, ok)
	}
	if got := r.Sender(workerID, testServer); got != SenderNone {
		t.Fatalf("Sender = %v, want none until the liaison's verbs are admitted", got)
	}
}
