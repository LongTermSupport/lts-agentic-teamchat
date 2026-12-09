package declare

import "testing"

func servedDecl(state string, members ...any) map[string]any {
	return map[string]any{
		"teamchat_teams":       []any{map[string]any{"team": "far", "state": state, "served_by": "host-a"}},
		"teamchat_lxc_members": members,
	}
}

// A host that runs no team and carries only a remote team's LXC seats declares them (issue 70).
func TestAnLXCMemberOfATeamServedElsewhereDecodes(t *testing.T) {
	got, err := Decode(encode(t, servedDecl("present", lxcEntry("far"))))
	if err != nil {
		t.Fatal(err)
	}
	if len(got.LXC) != 1 || !got.LXC[0].Remote || got.LXC[0].Team.String() != "far" {
		t.Fatalf("the member = %+v", got.LXC)
	}
	if len(got.Teams) != 0 || len(got.Served) != 1 {
		t.Errorf("a served team is no team this host runs: teams %v served %v", got.Teams, got.Served)
	}
}

// A member of a team this host runs is never marked remote.
func TestALocalTeamsLXCMemberIsNotRemote(t *testing.T) {
	got, err := Decode(encode(t, validDecl()))
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range got.LXC {
		if m.Remote {
			t.Errorf("a local team's member marked remote: %+v", m)
		}
	}
}

// A served team declared absent holds no member, as an absent local team holds none.
func TestAnLXCMemberOfAServedTeamDeclaredAbsentIsRefused(t *testing.T) {
	_, err := Decode(encode(t, servedDecl("absent", lxcEntry("far"))))
	wantField(t, err, "teamchat_lxc_members[0].team", "")
}

// A member of a team declared nowhere is still refused.
func TestAnLXCMemberOfAnUndeclaredTeamIsRefused(t *testing.T) {
	_, err := Decode(encode(t, servedDecl("present", lxcEntry("nowhere"))))
	wantField(t, err, "teamchat_lxc_members[0].team", "")
}
