package declare

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

// Plan 00002 Task 1.1: a team's `standbys`, the seat that stands in for the coordinator. One entry,
// held to every rule a coordinator passes, decoded strictly, gated as an ordered value, optional in
// an old approval file, and carried in team.json and approved.json. Which rows of DESIGN.md
// section 3 apply while a stand-in is acting needs a fact only the host tick has (Task 1.5); the
// declaration's own rows are tested here.

const primary1 = "myrepo.1+desk.podman"

func TestStandbysDecodes(t *testing.T) {
	tm, err := decodeTeam0(t, func(m map[string]any) { m["standbys"] = []any{podman2} })
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if !slices.Equal(tm.Standbys, []string{podman2}) {
		t.Fatalf("standbys %v", tm.Standbys)
	}
	none, err := decodeTeam0(t, func(map[string]any) {})
	if err != nil || none.Standbys != nil {
		t.Fatalf("no standbys: %v, %v", none.Standbys, err)
	}
	empty, err := decodeTeam0(t, func(m map[string]any) { m["standbys"] = []any{} })
	if err != nil || empty.Standbys != nil {
		t.Fatalf("an empty standbys: %v, %v", empty.Standbys, err)
	}
}

func TestStandbysRefused(t *testing.T) {
	const podman4 = "myrepo.4+desk.podman"
	cases := map[string]struct {
		edit func(map[string]any)
		want string
	}{
		"two entries":   {func(m map[string]any) { m["standbys"] = []any{podman2, podman4} }, "must hold 0 to 1 entries"},
		"not an array":  {func(m map[string]any) { m["standbys"] = podman2 }, "is not a list"},
		"not a string":  {func(m map[string]any) { m["standbys"] = []any{1} }, "is not a string"},
		"a human":       {func(m map[string]any) { m["standbys"] = []any{"alice"} }, "is not an agent handle"},
		"the probe":     {func(m map[string]any) { m["standbys"] = []any{"teamchat.probe+desk.host"} }, "is not an agent handle"},
		"a host member": {func(m map[string]any) { m["standbys"] = []any{host3} }, "is a host member, which is never the coordinator"},
		"the coordinator itself": {
			func(m map[string]any) { m["standbys"] = []any{primary1} },
			"is the team's coordinator, which cannot stand in for itself",
		},
		"no coordinator declared": {
			func(m map[string]any) {
				delete(m, "coordinator")
				m["standbys"] = []any{podman2}
			},
			"set coordinator first",
		},
		"the liaison": {
			func(m map[string]any) {
				m["duties"] = map[string]any{podman2: "liaison"}
				m["standbys"] = []any{podman2}
			},
			"is the team's liaison, which cannot stand in as coordinator",
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := decodeTeam0(t, c.edit)
			var fe *FieldError
			if !errors.As(err, &fe) || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err %v, want a field error with %q", err, c.want)
			}
		})
	}
}

// A team served elsewhere takes no standbys: this machine installs nothing for it.
func TestAServedTeamTakesNoStandbys(t *testing.T) {
	doc := validDecl()
	teams, ok := doc["teamchat_teams"].([]any)
	if !ok {
		t.Fatal("the fixture's teamchat_teams is not a list")
	}
	doc["teamchat_teams"] = append(teams, map[string]any{
		"team": "remote", "state": "present", "served_by": "elsewhere", "standbys": []any{podman2},
	})
	if _, err := Decode(encode(t, doc)); err == nil {
		t.Fatal("a served team with standbys was accepted")
	}
}

func TestStandbysInTheTeamFileAndInput(t *testing.T) {
	doc := inputDoc()
	docTeam(doc)["standbys"] = []any{podman2}
	in := readInput(t, doc)
	raw := in.Team.Canonical()
	if !strings.Contains(string(raw), `"standbys":["`+podman2+`"]`) {
		t.Fatalf("team.json %s", raw)
	}
	back, err := DecodeTeamFile(raw)
	if err != nil || !slices.Equal(back.Standbys, in.Team.Standbys) {
		t.Fatalf("team.json round trip %v, %v", back.Standbys, err)
	}
	again, err := DecodeInput(in.Encode())
	if err != nil || !slices.Equal(again.Team.Standbys, in.Team.Standbys) {
		t.Fatalf("input round trip %v, %v", again.Team.Standbys, err)
	}
	none := readInput(t, inputDoc()).Team.Canonical()
	if strings.Contains(string(none), `"standbys"`) {
		t.Fatalf("a team with no standby writes the key: %s", none)
	}
}

func TestAStandbyIsGated(t *testing.T) {
	approved := approvedOf(t, inputDoc())
	doc := inputDoc()
	docTeam(doc)["standbys"] = []any{podman2}
	got := Compare(approved, readInput(t, doc))
	want := []Difference{{Field: "standbys", Old: none, New: podman2}}
	if !slices.Equal(got, want) {
		t.Fatalf("Compare = %v, want %v", got, want)
	}
	if err := Hold(approved, readInput(t, doc)); err == nil {
		t.Fatal("Hold passed an unapproved standby")
	}
	changed := approvedOf(t, doc)
	docTeam(doc)["standbys"] = []any{"myrepo.4+desk.podman"}
	got = Compare(changed, readInput(t, doc))
	want = []Difference{{Field: "standbys", Old: podman2, New: "myrepo.4+desk.podman"}}
	if !slices.Equal(got, want) {
		t.Fatalf("Compare a changed standby = %v, want %v", got, want)
	}
	if err := Hold(changed, readInput(t, inputDoc())); err == nil {
		t.Fatal("Hold passed a removed standby as if it were approved")
	}
}

func TestApprovedFileCarriesStandbys(t *testing.T) {
	alpha := mustTeam("alpha")
	doc := inputDoc()
	docTeam(doc)["standbys"] = []any{podman2}
	g := readInput(t, doc).Gated()
	raw := EncodeApproved(alpha, g)
	if !strings.Contains(string(raw), `"standbys":["`+podman2+`"]`) {
		t.Fatalf("approved.json %s", raw)
	}
	back, err := DecodeApproved(raw, alpha)
	if err != nil || len(diff(g, back)) != 0 {
		t.Fatalf("round trip %v, %v", back.Standbys, err)
	}
	// A team with no standby writes no key, so its file is the one written before standbys existed,
	// and such a file approves none.
	empty := string(EncodeApproved(alpha, readInput(t, inputDoc()).Gated()))
	if strings.Contains(empty, `"standbys"`) {
		t.Fatalf("approved.json with no standby %s", empty)
	}
	if g, err := DecodeApproved([]byte(empty), alpha); err != nil || g.Standbys != nil {
		t.Fatalf("an approved.json without standbys: %v, %v", g.Standbys, err)
	}
	bad := strings.Replace(string(raw), `"`+podman2+`"]`, `"`+primary1+`"]`, 1)
	if _, err := DecodeApproved([]byte(bad), alpha); err == nil {
		t.Fatal("the coordinator as its own standby in approved.json was accepted")
	}
}

func TestApproveOneStandby(t *testing.T) {
	approved := approvedOf(t, inputDoc())
	doc := inputDoc()
	docTeam(doc)["standbys"] = []any{podman2}
	in := readInput(t, doc)
	for _, op := range []Op{OpAdd, OpSet} {
		g, err := Approve(approved, in, &Change{Field: "standbys", Op: op, Value: podman2})
		if err != nil || !slices.Equal(g.Standbys, []string{podman2}) {
			t.Fatalf("approve --%s: %v, %v", op, g.Standbys, err)
		}
	}
	g, err := Approve(approved, in, &Change{Field: "standbys", Op: OpSet, Value: podman2})
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []Change{
		{Field: "standbys", Op: OpAdd, Value: host3},
		{Field: "standbys", Op: OpAdd, Value: primary1},
		{Field: "standbys", Op: OpAdd, Value: "alice"},
		{Field: "standbys", Op: OpRemove, Value: podman2},
		{Field: "standbys", Op: "replace", Value: podman2},
	} {
		if _, err := Approve(approved, in, &bad); err == nil {
			t.Errorf("approve %+v accepted", bad)
		}
	}
	// With a standby approved already, --add of another is refused (one entry), --set replaces it,
	// --set of the same changes nothing, and --remove takes it away.
	if _, err := Approve(&g, in, &Change{Field: "standbys", Op: OpAdd, Value: "myrepo.4+desk.podman"}); err == nil {
		t.Error("a second standby was approved by --add")
	}
	if _, err := Approve(&g, in, &Change{Field: "standbys", Op: OpSet, Value: podman2}); err == nil {
		t.Error("--set of the standby it already has changed nothing and was accepted")
	}
	docTeam(doc)["standbys"] = []any{"myrepo.4+desk.podman"}
	if _, err := Approve(&g, readInput(t, doc), &Change{Field: "standbys", Op: OpSet, Value: "myrepo.4+desk.podman"}); err != nil {
		t.Fatalf("approve --set to replace: %v", err)
	}
	delete(docTeam(doc), "standbys")
	if _, err := Approve(&g, readInput(t, doc), &Change{Field: "standbys", Op: OpRemove, Value: podman2}); err != nil {
		t.Fatalf("approve --remove: %v", err)
	}
	if _, err := Approve(&g, readInput(t, doc), &Change{Field: "standbys", Op: OpRemove, Value: "myrepo.4+desk.podman"}); err == nil {
		t.Error("--remove of a handle that is not the standby was accepted")
	}
}

// DESIGN.md section 3, the rows a declaration alone decides: the stand-in becoming the declared
// coordinator is allowed, and it consumes its standbys entry, so the declaration needs no second
// edit; the coordinator changed to a third seat leaves the standby as it was.
func TestChangingTheCoordinatorAgainstAStandby(t *testing.T) {
	doc := inputDoc()
	docTeam(doc)["standbys"] = []any{podman2}
	approved := approvedOf(t, doc)

	docTeam(doc)["coordinator"] = podman2
	delete(docTeam(doc), "standbys")
	g, err := Approve(approved, readInput(t, doc), &Change{Field: "coordinator", Op: OpSet, Value: podman2})
	if err != nil || g.Coordinator != podman2 || g.Standbys != nil {
		t.Fatalf("the stand-in becomes the coordinator: %+v, %v", g, err)
	}

	doc = inputDoc()
	docTeam(doc)["standbys"] = []any{podman2}
	docTeam(doc)["coordinator"] = "myrepo.4+desk.podman"
	g, err = Approve(approved, readInput(t, doc), &Change{Field: "coordinator", Op: OpSet, Value: "myrepo.4+desk.podman"})
	if err != nil || g.Coordinator != "myrepo.4+desk.podman" || !slices.Equal(g.Standbys, []string{podman2}) {
		t.Fatalf("the coordinator changed to a third seat: %+v, %v", g, err)
	}
}
