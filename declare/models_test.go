package declare

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/modelladder"
)

// Plan 00003 Task 2.1: a team's optional `models`, the model and effort each seat declares it runs,
// checked against the floor of the seat's role when the declaration is read. A team that declares
// none is read exactly as before.

const (
	modelsPath = "teamchat_teams[0].models"
	coordSeat  = "myrepo.1+desk.podman"
)

func modelDoc(model, effort string) map[string]any {
	return map[string]any{"model": model, "effort": effort}
}

func TestModelsDecodes(t *testing.T) {
	tm, err := decodeTeam0(t, func(m map[string]any) {
		m["models"] = map[string]any{podman2: modelDoc("claude-opus-5-5", "high"), host3: modelDoc("sonnet-5.5", "medium")}
	})
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	got := tm.Models[podman2]
	if got.Model.Family != modelladder.Opus || got.Model.Major != 5 || got.Model.Minor != 5 || got.Effort != modelladder.High {
		t.Errorf("seat %s declares %+v", podman2, got)
	}
	if tm.Models[host3].Model.Family != modelladder.Sonnet || len(tm.Models) != 2 {
		t.Errorf("models %+v", tm.Models)
	}
}

func TestModelsAbsentIsNone(t *testing.T) {
	tm, err := decodeTeam0(t, func(map[string]any) {})
	if err != nil || tm.Models != nil {
		t.Fatalf("models %+v, %v", tm.Models, err)
	}
	if strings.Contains(string(tm.Canonical()), "models") {
		t.Error("a team with no models writes none into team.json")
	}
}

// With no floor declared for a role, any model is accepted: no seat that declares nothing, or
// declares a small model under no floor, is refused.
func TestModelsUnderNoFloorAreAccepted(t *testing.T) {
	_, err := decodeTeam0(t, func(m map[string]any) {
		m["models"] = map[string]any{podman2: modelDoc("claude-haiku-5-5", "low")}
	})
	if err != nil {
		t.Fatalf("a seat under no floor was refused: %v", err)
	}
}

func TestModelsRefused(t *testing.T) {
	type refusal struct {
		name, field, want string
		edit              func(map[string]any)
	}
	var cases []refusal
	add := func(name, field, want string, edit func(map[string]any)) {
		cases = append(cases, refusal{name: name, field: field, want: want, edit: edit})
	}
	seat := func(m map[string]any, handle string, v any) { m["models"] = map[string]any{handle: v} }
	floors := func(m map[string]any, role string, f map[string]any) {
		m["policy"] = map[string]any{"floors": map[string]any{role: f}}
	}
	add("not an object", modelsPath, "is not an object", func(m map[string]any) { m["models"] = "yes" })
	add("not a handle", modelsPath+".nobody", "is not an agent handle", func(m map[string]any) { seat(m, "nobody", modelDoc("sonnet", "low")) })
	add("unknown model", modelsPath+"."+podman2+".model", "is not on the model ladder", func(m map[string]any) { seat(m, podman2, modelDoc("gpt-5", "low")) })
	add("unknown effort", modelsPath+"."+podman2+".effort", "is not on the effort ladder", func(m map[string]any) { seat(m, podman2, modelDoc("sonnet-5.5", "ultra")) })
	add("model missing", modelsPath+"."+podman2+".model", "is required", func(m map[string]any) { seat(m, podman2, map[string]any{"effort": "low"}) })
	add("unknown key", modelsPath+"."+podman2+".speed", "is not a known key", func(m map[string]any) {
		seat(m, podman2, map[string]any{"model": "sonnet-5.5", "effort": "low", "speed": "fast"})
	})
	add("a worker below its floor", modelsPath+"."+podman2, "is below the floor of its role", func(m map[string]any) {
		floors(m, "worker", floorDoc("opus-5.5", "medium"))
		seat(m, podman2, modelDoc("claude-sonnet-5-5", "high"))
	})
	add("a worker's effort below its floor", modelsPath+"."+podman2, "is below the floor of its role", func(m map[string]any) {
		floors(m, "worker", floorDoc("sonnet", "high"))
		seat(m, podman2, modelDoc("claude-opus-5-5", "medium"))
	})
	add("the coordinator below its floor", modelsPath+"."+coordSeat, "is below the floor of its role", func(m map[string]any) {
		m["coordinator"] = coordSeat
		floors(m, "coordinator", floorDoc("opus-5.5", "medium"))
		seat(m, coordSeat, modelDoc("claude-sonnet-5-5", "high"))
	})
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := decodeTeam0(t, tc.edit)
			if err == nil {
				t.Fatal("the models were accepted")
			}
			wantField(t, err, tc.field, "")
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("the error %q does not say %q", err, tc.want)
			}
		})
	}
}

// A refusal names the role and the floor, never the model the seat declared.
func TestAModelRefusalDoesNotEchoTheDeclaredModel(t *testing.T) {
	_, err := decodeTeam0(t, func(m map[string]any) {
		m["policy"] = map[string]any{"floors": map[string]any{"worker": floorDoc("opus-5.5", "medium")}}
		m["models"] = map[string]any{podman2: modelDoc("claude-sonnet-5-5", "high")}
	})
	if err == nil {
		t.Fatal("accepted")
	}
	for _, echoed := range []string{"claude-sonnet-5-5", "sonnet"} {
		if strings.Contains(err.Error(), echoed) {
			t.Errorf("the refusal %q echoes %q", err, echoed)
		}
	}
	if !strings.Contains(err.Error(), "worker") || !strings.Contains(err.Error(), "opus-5.5") {
		t.Errorf("the refusal %q does not name the role and the floor", err)
	}
}

func TestModelsRoundTripThroughTeamJSON(t *testing.T) {
	tm, err := decodeTeam0(t, func(m map[string]any) {
		m["models"] = map[string]any{host3: modelDoc("opus-5.5", "high"), podman2: modelDoc("claude-sonnet-5-5", "low")}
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
	if back.Models[host3].Effort != modelladder.High || len(back.Models) != 2 {
		t.Errorf("models after the round trip %+v", back.Models)
	}
}
