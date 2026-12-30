package proto

import (
	"strings"
	"testing"
)

// Plan 00002 Task 1.8c: a coordinator whose sync has failed too long, while a standby is declared,
// is told to treat itself as not the coordinator until the roster is verified again, and that it
// will be told who leads; and when sync returns it is told so with who leads, from the record.
func TestAFencedCoordinatorIsToldToStandDown(t *testing.T) {
	got := standingNotice(t, MembershipTeam{Role: RoleCoordinator, Fence: FenceLost})
	wantLines(t, "fence lost", got, membershipFrame(
		"teamchat: in team myteam you have lost the team's bus and a standby is declared: treat yourself as not the coordinator, "+
			"and send nothing as the coordinator, until the team's roster is verified again; you will then be told who leads.",
		"teamchat: this session's teams are now: myteam.",
	)...)
}

func TestTheBusBackIsToldWithWhoLeads(t *testing.T) {
	still := standingNotice(t, MembershipTeam{Role: RoleCoordinator, Fence: FenceBack})
	if !strings.Contains(strings.Join(still, "\n"), "teamchat: in team myteam the team's bus is back: you are still the coordinator: ") {
		t.Fatalf("the coordinator that kept the role: %q", still)
	}
	worker := standingNotice(t, MembershipTeam{Role: RoleWorker, Coordinator: envCoord, Was: WasCoordinator, Fence: FenceBack})
	if !strings.Contains(strings.Join(worker, "\n"), "the team's bus is back: you no longer lead: you are a worker; the coordinator is "+envCoord+".") {
		t.Fatalf("the demoted seat: %q", worker)
	}
}

func TestFenceSlots(t *testing.T) {
	for name, mt := range map[string]MembershipTeam{
		"an unknown fence":        {Role: RoleCoordinator, Fence: "maybe"},
		"a worker told the fence": {Role: RoleWorker, Coordinator: envCoord, Fence: FenceLost},
	} {
		t.Run(name, func(t *testing.T) {
			mt.Team, mt.Current = envTeam, true
			if _, err := (Membership{Roles: []MembershipTeam{mt}, Teams: []string{envTeam}}).Render(envNonce); err == nil {
				t.Fatal("rendered")
			}
		})
	}
}
