package proto

import (
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
)

// Plan 00003 Task 4.2: decode first. The roster learns the role values reviewer, collaborator,
// deployer and suspended, and one optional top-level key, `policy`. The key is written only when
// set, so the roster of a team with no policy is byte for byte what it was; no writer exists yet.
const rolesPolicyFixture = "testdata/roster-roles-policy.json"

func rolesPolicyText(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile(rolesPolicyFixture)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func decodeRolesPolicy(t *testing.T, text string) (Roster, error) {
	t.Helper()
	return DecodeRoster(mustParse(t, text), testServer, testTeam, mainRoom)
}

func TestRosterDecodesTheNewRolesAndPolicy(t *testing.T) {
	r, err := decodeRolesPolicy(t, rolesPolicyText(t))
	if err != nil {
		t.Fatalf("DecodeRoster: %v", err)
	}
	want := map[int]string{3: RoleReviewer, 4: RoleCollaborator, 5: RoleDeployer, 6: RoleSuspended}
	for n, role := range want {
		id := UserID("myrepo."+string(rune('0'+n))+"+desk.lxc", testServer)
		if got := r.Members[id].Role; got != role {
			t.Errorf("member %d role = %q, want %q", n, got, role)
		}
	}
	p := r.Policy
	alice := "@alice:" + testServer
	floor := p.Floors[RoleDeployer]
	if floor.Model != "opus-5.5" || floor.Effort != "medium" || p.Deployers != 1 ||
		!slices.Equal(p.Authorisers, []string{alice}) || !slices.Equal(p.Allow, []string{"reviewers_talk"}) {
		t.Fatalf("policy = %+v", p)
	}
}

func TestRosterPolicyRoundTripsAndItsWireFormIsFrozen(t *testing.T) {
	r, err := decodeRolesPolicy(t, rolesPolicyText(t))
	if err != nil {
		t.Fatal(err)
	}
	want := `"policy":{"floors":{"deployer":{"model":"opus-5.5","effort":"medium"}},"deployers":1,` +
		`"authorisers":["@alice:` + testServer + `"],"allow":["reviewers_talk"]}`
	if got := string(r.Encode().Compact()); !strings.Contains(got, want) {
		t.Fatalf("the wire form of the key is not frozen: %s", got)
	}
	back, err := DecodeRoster(r.Encode(), testServer, testTeam, mainRoom)
	if err != nil || !back.Encode().Equal(r.Encode()) {
		t.Fatalf("Encode round trip changed the roster: %v", err)
	}
}

func TestRosterWithNoPolicyWritesNoKey(t *testing.T) {
	r, err := decodeRolesPolicy(t, rolesPolicyText(t))
	if err != nil {
		t.Fatal(err)
	}
	r.Policy = Policy{}
	if strings.Contains(string(r.Encode().Compact()), "policy") {
		t.Fatalf("a roster with no policy writes the key: %s", r.Encode().Compact())
	}
}

// An older decoder ignores the key and reads the rest, so this one reads the fixture the same, key
// aside, as the fixture with the key removed. (An older kit refuses a role value it does not know:
// that is why writers wait for the kit that decodes them.)
func TestARosterWithAPolicyReadsAsAnOrdinaryTeamKeyAside(t *testing.T) {
	text := rolesPolicyText(t)
	i := strings.Index(text, `,
  "policy"`)
	if i < 0 {
		t.Fatal("the fixture has no policy key to remove")
	}
	without, err := decodeRolesPolicy(t, text[:i]+"\n}\n")
	if err != nil {
		t.Fatalf("the fixture without the key: %v", err)
	}
	if !without.Policy.IsZero() {
		t.Fatalf("a roster with no key has a policy: %+v", without.Policy)
	}
	with, err := decodeRolesPolicy(t, text)
	if err != nil {
		t.Fatal(err)
	}
	with.Policy = Policy{}
	if !with.SameExceptRev(without) {
		t.Fatal("the key changes anything but itself")
	}
}

func TestRosterRefusesABadPolicy(t *testing.T) {
	text := rolesPolicyText(t)
	i := strings.Index(text, `,
  "policy"`)
	if i < 0 {
		t.Fatal("the fixture has no policy key")
	}
	alice := `"@alice:` + testServer + `"`
	cases := map[string]string{
		"not an object":                    `[]`,
		"deployers above four":             `{"deployers":5,"authorisers":[` + alice + `]}`,
		"deployers negative":               `{"deployers":-1}`,
		"deployers not an integer":         `{"deployers":"1","authorisers":[` + alice + `]}`,
		"deployers and no authoriser":      `{"deployers":1}`,
		"an authoriser and no deployers":   `{"authorisers":[` + alice + `]}`,
		"an authoriser that is no human":   `{"deployers":1,"authorisers":["@bob:` + testServer + `"]}`,
		"an authoriser twice":              `{"deployers":1,"authorisers":[` + alice + `,` + alice + `]}`,
		"an allowance that is not known":   `{"allow":["everyone_talks"]}`,
		"an allowance twice":               `{"allow":["workers_talk","workers_talk"]}`,
		"allow that is not a list":         `{"allow":"workers_talk"}`,
		"a floor of no role":               `{"floors":{"":{"model":"opus-5.5","effort":"medium"}}}`,
		"a floor of an unknown role":       `{"floors":{"admiral":{"model":"opus-5.5","effort":"medium"}}}`,
		"a floor with no effort":           `{"floors":{"worker":{"model":"opus-5.5"}}}`,
		"a floor with no model":            `{"floors":{"worker":{"effort":"medium"}}}`,
		"a floor that is not an object":    `{"floors":{"worker":"opus-5.5"}}`,
		"floors that are not an object":    `{"floors":[]}`,
		"a floor with a number for model":  `{"floors":{"worker":{"model":7,"effort":"medium"}}}`,
		"a floor with an empty model name": `{"floors":{"worker":{"model":"","effort":"medium"}}}`,
	}
	for name, body := range cases {
		_, err := decodeRolesPolicy(t, text[:i]+`,"policy":`+body+"\n}\n")
		if re, ok := errors.AsType[*RosterError](err); !ok || re.Rule != "policy" {
			t.Errorf("%s: err = %v, want the policy rule", name, err)
		}
	}
}

func TestASuspendedSeatHasNoPrivileges(t *testing.T) {
	r, err := decodeRolesPolicy(t, rolesPolicyText(t))
	if err != nil {
		t.Fatal(err)
	}
	id := UserID("myrepo.6+desk.lxc", testServer)
	if got := r.Sender(id, testServer); got != SenderNone {
		t.Errorf("a suspended seat is class %v, want none", got)
	}
	if r.AddressableAgent(id) {
		t.Error("a suspended seat is addressable")
	}
	if c, ok := r.Coordinator(); !ok || c != UserID("myrepo.1+desk.lxc", testServer) {
		t.Errorf("Coordinator = %q, %v", c, ok)
	}
}
