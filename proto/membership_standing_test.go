package proto

import "testing"

func standingNotice(t *testing.T, mt MembershipTeam) []string {
	t.Helper()
	mt.Team, mt.Current = envTeam, true
	return mustMembership(t, Membership{Roles: []MembershipTeam{mt}, Teams: []string{envTeam}})
}

// Plan 00002 Task 1.8a: a seat that stands in for the declared primary is told so, and that its
// procedure has a section on what a stand-in may not do.
func TestAStandInIsToldItStandsInForThePrimary(t *testing.T) {
	got := standingNotice(t, MembershipTeam{Role: RoleCoordinator, StandingFor: envCoord})
	wantLines(t, "standing in", got, membershipFrame(
		"teamchat: in team myteam you are the coordinator, standing in for "+envCoord+": load the teamchat:coordinator skill, your procedure, now; "+
			"its standing-in section says what a stand-in may not do. Human posts made in the questions room while the coordinator changed "+
			"may not have been delivered to you; to see the open ones, run teamchat questions --team myteam.",
		"teamchat: this session's teams are now: myteam.",
	)...)
}

// The primary coming back is told to the stand-in while it still leads: its role is the same, so it is
// a role line of its own, naming the one who is returning and the step that hands the team back.
func TestAStandInIsToldThePrimaryIsReturning(t *testing.T) {
	got := standingNotice(t, MembershipTeam{Role: RoleCoordinator, StandingFor: envCoord, Returning: true})
	wantLines(t, "returning", got, membershipFrame(
		"teamchat: in team myteam "+envCoord+" is returning: you are still the coordinator, standing in for it, "+
			"until you hand the team back as the standing-in section of the teamchat:coordinator skill says.",
		"teamchat: this session's teams are now: myteam.",
	)...)
}

// A stand-in whose time is over, the primary leading again, is told so and who leads, and a
// coordinator that is a worker now is told it no longer leads.
func TestADemotedSeatIsToldItNoLongerLeads(t *testing.T) {
	for name, tc := range map[string]struct {
		was  string
		want string
	}{
		"stand-in": {WasStandingIn, "teamchat: in team myteam your time standing in is over: you are a worker; the coordinator is " + envCoord + "."},
		"leader":   {WasCoordinator, "teamchat: in team myteam you no longer lead: you are a worker; the coordinator is " + envCoord + "."},
		"neither":  {"", "teamchat: in team myteam you are a worker; the coordinator is " + envCoord + "."},
	} {
		t.Run(name, func(t *testing.T) {
			got := standingNotice(t, MembershipTeam{Role: RoleWorker, Coordinator: envCoord, Was: tc.was})
			wantLines(t, name, got, membershipFrame(tc.want, "teamchat: this session's teams are now: myteam.")...)
		})
	}
}

// A demoted seat's line says who leads only from a record verified current, and says it does not
// know otherwise, as every coordinator clause does (issue 192).
func TestADemotedSeatIsNeverToldAnAbsenceFromARecordNotCurrent(t *testing.T) {
	mt := MembershipTeam{Team: envTeam, Role: RoleWorker, Was: WasCoordinator, Current: false}
	got := mustMembership(t, Membership{Roles: []MembershipTeam{mt}, Teams: []string{envTeam}})
	wantLines(t, "not current", got, membershipFrame(
		"teamchat: in team myteam you no longer lead: you are a worker; the coordinator is not known yet: run teamchat status --team myteam.",
		"teamchat: this session's teams are now: myteam.",
	)...)
}

func TestStandingSlots(t *testing.T) {
	for name, tc := range map[string]struct {
		mt   MembershipTeam
		slot string
	}{
		"standing for a bad handle": {MembershipTeam{Role: RoleCoordinator, StandingFor: "a b"}, "standing"},
		"a worker standing":         {MembershipTeam{Role: RoleWorker, StandingFor: envCoord}, "standing"},
		"returning, not standing":   {MembershipTeam{Role: RoleCoordinator, Returning: true}, "standing"},
		"was, an unknown value":     {MembershipTeam{Role: RoleWorker, Was: "boss"}, "was"},
		"a coordinator that was":    {MembershipTeam{Role: RoleCoordinator, Was: WasCoordinator}, "was"},
	} {
		t.Run(name, func(t *testing.T) {
			tc.mt.Team, tc.mt.Current = envTeam, true
			_, err := Membership{Roles: []MembershipTeam{tc.mt}, Teams: []string{envTeam}}.Render(envNonce)
			if got := slotOf(err); got != tc.slot {
				t.Fatalf("slot %q (%v), want %q", got, err, tc.slot)
			}
		})
	}
}
