package declare

import (
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/duty"
)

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

func servedWith(extra map[string]any) map[string]any {
	doc := servedDecl("present", lxcEntry("far"))
	entry, ok := doc["teamchat_teams"].([]any)[0].(map[string]any)
	if !ok {
		panic("the served entry is not an object")
	}
	for k, v := range extra {
		entry[k] = v
	}
	return doc
}

// A served team's entry carries the coordinator and duties a local one does, and RemoteInputs
// hands them on: a remote seat declared liaison is a liaison, one with no duty a worker.
func TestAServedTeamCarriesItsCoordinatorAndDuties(t *testing.T) {
	const coordinator = "myrepo.1+desk.podman"
	got, err := Decode(encode(t, servedWith(map[string]any{
		"coordinator": coordinator, "duties": map[string]any{podman2: "liaison"},
	})))
	if err != nil {
		t.Fatal(err)
	}
	in := got.RemoteInputs()
	if len(in) != 1 {
		t.Fatalf("remote inputs %v", in)
	}
	if d := in[0].Team.DutyOf(podman2); d != duty.Liaison {
		t.Errorf("the liaison's duty = %s", d)
	}
	if d := in[0].Team.DutyOf(coordinator); d != duty.Coordinator {
		t.Errorf("the coordinator's duty = %s", d)
	}
	if d := in[0].Team.DutyOf("myrepo.4+desk.lxc"); d != duty.Worker {
		t.Errorf("another seat's duty = %s, want worker", d)
	}
}

func TestAServedTeamWithNoDutiesMakesWorkers(t *testing.T) {
	got, err := Decode(encode(t, servedDecl("present", lxcEntry("far"))))
	if err != nil {
		t.Fatal(err)
	}
	if d := got.RemoteInputs()[0].Team.DutyOf(podman2); d != duty.Worker {
		t.Errorf("duty = %s, want worker", d)
	}
}

// The same checks as a local team's apply to a served team's duties.
func TestAServedTeamsMalformedDutiesAreADeclarationError(t *testing.T) {
	for name, c := range map[string]struct {
		extra map[string]any
		field string
	}{
		"unknown duty":       {map[string]any{"duties": map[string]any{podman2: "reviewer"}}, "teamchat_teams[0].duties." + podman2},
		"not an object":      {map[string]any{"duties": []any{podman2}}, "teamchat_teams[0].duties"},
		"liaison, no leader": {map[string]any{"duties": map[string]any{podman2: "liaison"}}, "teamchat_teams[0].duties." + podman2},
		"bad coordinator":    {map[string]any{"coordinator": "alice"}, "teamchat_teams[0].coordinator"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := Decode(encode(t, servedWith(c.extra)))
			wantField(t, err, c.field, "")
		})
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
