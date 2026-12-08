package declare

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/modelladder"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/roles"
)

// Plan 00003 Task 1.3: a team's `policy`: per-role model floors, how many deployers, who authorises
// a deploy, and the allowances. Decoded strictly, gated with the security fields, carried in
// team.json and approved.json, and optional everywhere so an old file approves none.

const policyPath = "teamchat_teams[0].policy"

func policyDoc(floors map[string]any, deployers int, authorisers, allow []any) map[string]any {
	p := map[string]any{}
	if floors != nil {
		p["floors"] = floors
	}
	if deployers != 0 {
		p["deployers"] = deployers
	}
	if authorisers != nil {
		p["authorisers"] = authorisers
	}
	if allow != nil {
		p["allow"] = allow
	}
	return p
}

func floorDoc(model, effort string) map[string]any {
	return map[string]any{"model": model, "effort": effort}
}

// inputWithTeam is alpha's one-team input with the team edited.
func inputWithTeam(t *testing.T, edit func(map[string]any)) Input {
	t.Helper()
	doc := inputDoc()
	edit(docTeam(doc))
	return readInput(t, doc)
}

func TestPolicyDecodes(t *testing.T) {
	tm, err := decodeTeam0(t, func(m map[string]any) {
		m["policy"] = policyDoc(
			map[string]any{"deployer": floorDoc("opus-5.5", "high"), "coordinator": floorDoc("sonnet", "medium")},
			2, []any{"alice"}, []any{"workers_talk", "reviewers_talk"})
	})
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	p := tm.Policy
	dep, err := modelladder.ParseFloor("opus-5.5", modelladder.High)
	if err != nil {
		t.Fatal(err)
	}
	if p.Floors[roles.Deployer] != dep || len(p.Floors) != 2 {
		t.Errorf("floors %+v, want the deployer's opus-5.5 at high and the coordinator's", p.Floors)
	}
	if p.Deployers != 2 || len(p.Authorisers) != 1 || p.Authorisers[0] != "alice" {
		t.Errorf("deployers %d, authorisers %v", p.Deployers, p.Authorisers)
	}
	if len(p.Allow) != 2 || p.Allow[0] != "reviewers_talk" || p.Allow[1] != "workers_talk" {
		t.Errorf("allow %v, want the allowances sorted", p.Allow)
	}
}

func TestPolicyAbsentIsNone(t *testing.T) {
	tm, err := decodeTeam0(t, func(map[string]any) {})
	if err != nil || !tm.Policy.IsZero() {
		t.Fatalf("policy %+v, %v", tm.Policy, err)
	}
	if strings.Contains(string(tm.Canonical()), "policy") {
		t.Error("a team with no policy writes none into team.json")
	}
}

func TestPolicyRefused(t *testing.T) {
	type refusal struct {
		name, field, want string
		policy            any
	}
	var cases []refusal
	add := func(name string, policy any, field, want string) {
		cases = append(cases, refusal{name: name, field: field, want: want, policy: policy})
	}
	floors := func(role string, f map[string]any) map[string]any {
		return policyDoc(map[string]any{role: f}, 0, nil, nil)
	}
	add("unknown key", map[string]any{"mystery": 1}, policyPath+".mystery", "is not a known key")
	add("unknown role", floors("janitor", floorDoc("sonnet", "low")), policyPath+".floors.janitor", "is not a role")
	add("unknown model", floors("worker", floorDoc("gpt-5", "low")), policyPath+".floors.worker.model", "is not on the model ladder")
	add("unknown effort", floors("worker", floorDoc("sonnet", "ultra")), policyPath+".floors.worker.effort", "is not on the effort ladder")
	add("floor without a model", floors("worker", map[string]any{"effort": "low"}), policyPath+".floors.worker.model", "is required")
	add("deployer floor below, family", floors("deployer", floorDoc("haiku", "high")), policyPath+".floors.deployer", "is below the least a deployer may run")
	add("deployer floor below, effort", floors("deployer", floorDoc("opus-5.5", "low")), policyPath+".floors.deployer", "is below the least a deployer may run")
	add("too many deployers", policyDoc(nil, 5, []any{"alice"}, nil), policyPath+".deployers", "is not 0 to 4")
	add("negative deployers", map[string]any{"deployers": -1}, policyPath+".deployers", "is not 0 to 4")
	add("deployers not a number", map[string]any{"deployers": "two"}, policyPath+".deployers", "is not an integer")
	add("deployer without authorisers", policyDoc(nil, 1, nil, nil), policyPath+".authorisers", "is required when deployers is above 0")
	add("deployer with no authoriser listed", policyDoc(nil, 1, []any{}, nil), policyPath+".authorisers", "must hold 1 to")
	add("authorisers without a deployer", policyDoc(nil, 0, []any{"alice"}, nil), policyPath+".authorisers", "is allowed only when deployers is above 0")
	add("authoriser not a human of the team", policyDoc(nil, 1, []any{"carol"}, nil), policyPath+".authorisers[0]", "is not one of the team's humans")
	add("authoriser twice", policyDoc(nil, 1, []any{"alice", "alice"}, nil), policyPath+".authorisers[1]", "is listed twice")
	add("unknown allowance", policyDoc(nil, 0, nil, []any{"everyone_talks"}), policyPath+".allow[0]", "is not an allowance")
	add("allowance twice", policyDoc(nil, 0, nil, []any{"workers_talk", "workers_talk"}), policyPath+".allow[1]", "is listed twice")
	add("not an object", "yes", policyPath, "is not an object")
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := decodeTeam0(t, func(m map[string]any) { m["policy"] = tc.policy })
			if err == nil {
				t.Fatal("the policy was accepted")
			}
			wantField(t, err, tc.field, "")
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("the error %q does not say %q", err, tc.want)
			}
		})
	}
}

// A policy holds only what a team declared; the role contract supplies the rest.
func TestAPolicyHoldsOnlyWhatWasDeclared(t *testing.T) {
	tm, err := decodeTeam0(t, func(m map[string]any) {
		m["policy"] = policyDoc(nil, 1, []any{"bob"}, nil)
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(tm.Policy.Floors) != 0 {
		t.Errorf("floors %+v, want none declared", tm.Policy.Floors)
	}
}

func TestPolicyRoundTripsThroughTeamJSON(t *testing.T) {
	tm, err := decodeTeam0(t, func(m map[string]any) {
		m["policy"] = policyDoc(map[string]any{"worker": floorDoc("sonnet", "medium")}, 3, []any{"bob", "alice"}, []any{"workers_talk"})
	})
	if err != nil {
		t.Fatal(err)
	}
	back, err := DecodeTeamFile(tm.Canonical())
	if err != nil {
		t.Fatalf("DecodeTeamFile: %v", err)
	}
	if string(back.Canonical()) != string(tm.Canonical()) {
		t.Errorf("team.json does not round trip:\n%s\n%s", tm.Canonical(), back.Canonical())
	}
	if back.Policy.Deployers != 3 || back.Policy.Floors[roles.Worker].Family != modelladder.Sonnet {
		t.Errorf("policy after the round trip %+v", back.Policy)
	}
}

// The gate: a policy is a security field, so a change of it is a SECURITY difference, an old
// approval holds none, and an approval carries it.
func TestPolicyIsGated(t *testing.T) {
	in := inputWithTeam(t, func(m map[string]any) {
		m["policy"] = policyDoc(nil, 1, []any{"alice"}, nil)
	})
	approved := in.Gated()
	approved.Policy = Policy{}
	diffs := Compare(&approved, in)
	var found bool
	for _, d := range diffs {
		if d.Field == keyPolicy && d.Old == "-" && strings.Contains(d.New, `"deployers":1`) {
			found = true
		}
	}
	if !found {
		t.Fatalf("differences %+v, want one for policy from - to the policy", diffs)
	}
	same := in.Gated()
	if d := Compare(&same, in); len(d) != 0 {
		t.Errorf("an approved policy differs: %+v", d)
	}
}

func TestApprovedCarriesThePolicyAndAnOldOneHoldsNone(t *testing.T) {
	in := inputWithTeam(t, func(m map[string]any) {
		m["policy"] = policyDoc(map[string]any{"deployer": floorDoc("opus-5.5", "medium")}, 1, []any{"bob"}, nil)
	})
	id := in.ID()
	raw := EncodeApproved(id, in.Gated())
	got, err := DecodeApproved(raw, id)
	if err != nil {
		t.Fatalf("DecodeApproved: %v", err)
	}
	if string(EncodeApproved(id, got)) != string(raw) {
		t.Errorf("approved.json does not round trip:\n%s\n%s", raw, EncodeApproved(id, got))
	}
	old := inputWithTeam(t, func(map[string]any) {})
	oldRaw := EncodeApproved(id, old.Gated())
	if strings.Contains(string(oldRaw), "policy") {
		t.Errorf("an approval of a team with no policy names one: %s", oldRaw)
	}
	g, err := DecodeApproved(oldRaw, id)
	if err != nil || !g.Policy.IsZero() {
		t.Errorf("an old approval: policy %+v, %v", g.Policy, err)
	}
}

func TestApproveSetsThePolicy(t *testing.T) {
	in := inputWithTeam(t, func(m map[string]any) {
		m["policy"] = policyDoc(nil, 1, []any{"alice"}, nil)
	})
	cur := in.Gated()
	prior := cur
	prior.Policy = Policy{}
	ch := Change{Field: keyPolicy, Op: OpSet, Value: `{"deployers":1,"authorisers":["alice"]}`}
	got, err := Approve(&prior, in, &ch)
	if err != nil {
		t.Fatalf("Approve: %v", err)
	}
	if got.Policy.Deployers != 1 {
		t.Errorf("approved policy %+v", got.Policy)
	}
	if _, err := Approve(&cur, in, &ch); err == nil {
		t.Error("setting the policy it already has changes nothing, and is refused")
	}
	bad := Change{Field: keyPolicy, Op: OpAdd, Value: `{}`}
	if _, err := Approve(&prior, in, &bad); err == nil {
		t.Error("policy takes --set alone")
	}
	worse := Change{Field: keyPolicy, Op: OpSet, Value: `{"deployers":9}`}
	if _, err := Approve(&prior, in, &worse); err == nil {
		t.Error("a policy that breaks a rule is refused at approve")
	}
}
