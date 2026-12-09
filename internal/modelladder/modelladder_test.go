package modelladder_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/modelladder"
)

// The model ids parse in the spellings a status line and a floor use, and a model that is not on
// the ladder is a named error, never a pass (Plan 00003 D2, D17).
func TestParseModel(t *testing.T) {
	for _, tc := range []struct {
		in     string
		family modelladder.Family
		major  int
		minor  int
	}{
		{"claude-opus-5-5", modelladder.Opus, 5, 5},
		{"claude-sonnet-5-5", modelladder.Sonnet, 5, 5},
		{"claude-haiku-5-5", modelladder.Haiku, 5, 5},
		{"claude-fable-5-2", modelladder.Fable, 5, 2},
		{"opus-5.5", modelladder.Opus, 5, 5},
		{"claude-opus-5-5[1m]", modelladder.Opus, 5, 5},
		{"claude-opus-5", modelladder.Opus, 5, 0},
	} {
		m, err := modelladder.ParseModel(tc.in)
		if err != nil {
			t.Fatalf("%q: %v", tc.in, err)
		}
		if m.Family != tc.family || m.Major != tc.major || m.Minor != tc.minor {
			t.Errorf("%q = %+v, want family %v %d.%d", tc.in, m, tc.family, tc.major, tc.minor)
		}
	}
}

func TestParseModelRefusesWhatIsNotOnTheLadder(t *testing.T) {
	for _, in := range []string{"", "gpt-5", "claude-", "claude-opus", "claude-opus-x-5", "claude-mystery-5-5", "claude-opus-5-5-5-5", "claude-opus--5", "claude-opus-5-5[", "claude-opus-5-5[1m", "claude-opus-999999999999-1"} {
		if _, err := modelladder.ParseModel(in); !errors.Is(err, modelladder.ErrNotOnTheLadder) {
			t.Errorf("%q: error %v, want ErrNotOnTheLadder", in, err)
		}
	}
}

func TestParseEffort(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want modelladder.Effort
	}{
		{"low", modelladder.Low},
		{"medium", modelladder.Medium},
		{"high", modelladder.High},
		{"xhigh", modelladder.XHigh},
		{"max", modelladder.Max},
	} {
		got, err := modelladder.ParseEffort(tc.in)
		if err != nil || got != tc.want {
			t.Errorf("%q = %v, %v, want %v", tc.in, got, err, tc.want)
		}
	}
	for _, in := range []string{"", "ultra", "HIGH", "medium "} {
		if _, err := modelladder.ParseEffort(in); !errors.Is(err, modelladder.ErrNotOnTheLadder) {
			t.Errorf("%q: error %v, want ErrNotOnTheLadder", in, err)
		}
	}
}

func TestTheLaddersAreInOrder(t *testing.T) {
	families := []modelladder.Family{modelladder.Haiku, modelladder.Sonnet, modelladder.Opus, modelladder.Fable}
	if !slices.IsSorted(families) || len(slices.Compact(slices.Clone(families))) != len(families) {
		t.Error("the families are not in order haiku, sonnet, opus, fable, each above the one before")
	}
	if modelladder.Family(0).String() != "unknown" || modelladder.Opus.String() != "opus" {
		t.Error("a family is named by its id spelling, and the zero family is unknown")
	}
	efforts := []modelladder.Effort{modelladder.Low, modelladder.Medium, modelladder.High, modelladder.XHigh, modelladder.Max}
	if !slices.IsSorted(efforts) || len(slices.Compact(slices.Clone(efforts))) != len(efforts) {
		t.Error("the efforts are not in order, each above the one before")
	}
}

// D2: family first, version only within a family; D17: an effort not reported fails a floor.
func TestMeets(t *testing.T) {
	floor := func(model string, effort modelladder.Effort) modelladder.Floor {
		f, err := modelladder.ParseFloor(model, effort)
		if err != nil {
			t.Fatal(err)
		}
		return f
	}
	model := func(id string) modelladder.Model {
		m, err := modelladder.ParseModel(id)
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	for _, tc := range []struct {
		name     string
		observed modelladder.Model
		effort   modelladder.Effort
		floor    modelladder.Floor
		want     bool
	}{
		{"the same model and effort", model("claude-opus-5-5"), modelladder.Medium, floor("opus-5.5", modelladder.Medium), true},
		{"an older version of the family", model("claude-opus-5-2"), modelladder.Medium, floor("opus-5.5", modelladder.Medium), false},
		{"a newer version of the family", model("claude-opus-5-6"), modelladder.Medium, floor("opus-5.5", modelladder.Medium), true},
		{"a higher family whatever its version", model("claude-fable-5-2"), modelladder.Medium, floor("opus-5.5", modelladder.Medium), true},
		{"a lower family whatever its version", model("claude-sonnet-9-9"), modelladder.Medium, floor("opus-5.5", modelladder.Medium), false},
		{"a family-only floor takes any version", model("claude-sonnet-1-0"), modelladder.Medium, floor("sonnet", modelladder.Medium), true},
		{"a lower effort", model("claude-opus-5-5"), modelladder.Low, floor("opus-5.5", modelladder.Medium), false},
		{"a higher effort", model("claude-opus-5-5"), modelladder.Max, floor("opus-5.5", modelladder.Medium), true},
		{"an effort not reported", model("claude-opus-5-5"), modelladder.EffortUnknown, floor("opus-5.5", modelladder.Medium), false},
	} {
		if got := modelladder.Meets(tc.observed, tc.effort, tc.floor); got != tc.want {
			t.Errorf("%s: Meets = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// AllowsModel and AllowsEffort are the two halves of Meets, one for a model named on a command line
// and one for an effort, each judged alone.
func TestAllowsModelAndEffortAlone(t *testing.T) {
	f, err := modelladder.ParseFloor("opus-5.5", modelladder.Medium)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		id   string
		want bool
	}{
		{"claude-opus-5-5", true}, {"claude-opus-5-4", false}, {"claude-fable-5-0", true}, {"claude-sonnet-9-9", false},
	} {
		m, err := modelladder.ParseModel(tc.id)
		if err != nil {
			t.Fatal(err)
		}
		if got := f.AllowsModel(m); got != tc.want {
			t.Errorf("AllowsModel(%s) = %v, want %v", tc.id, got, tc.want)
		}
	}
	for _, tc := range []struct {
		e    modelladder.Effort
		want bool
	}{
		{modelladder.EffortUnknown, false}, {modelladder.Low, false}, {modelladder.Medium, true}, {modelladder.Max, true},
	} {
		if got := f.AllowsEffort(tc.e); got != tc.want {
			t.Errorf("AllowsEffort(%v) = %v, want %v", tc.e, got, tc.want)
		}
	}
	if (modelladder.Floor{}).AllowsModel(modelladder.Model{Family: modelladder.Opus}) || (modelladder.Floor{}).AllowsEffort(modelladder.Max) {
		t.Error("no floor allows nothing")
	}
}

func TestParseFloorRefusesAnUnknownEffortOrModel(t *testing.T) {
	if _, err := modelladder.ParseFloor("opus-5.5", modelladder.EffortUnknown); !errors.Is(err, modelladder.ErrNotOnTheLadder) {
		t.Errorf("a floor with no effort: %v", err)
	}
	if _, err := modelladder.ParseFloor("mystery", modelladder.Medium); !errors.Is(err, modelladder.ErrNotOnTheLadder) {
		t.Errorf("a floor of an unknown family: %v", err)
	}
}

// A floor is spelt as ParseFloor reads it, so a policy written out reads back to the same floor.
func TestAFloorsTextReadsBack(t *testing.T) {
	for _, model := range []string{"sonnet", "opus", "opus-5.5", "fable-5.2", "haiku-1.0"} {
		for _, effort := range []modelladder.Effort{modelladder.Low, modelladder.Medium, modelladder.Max} {
			f, err := modelladder.ParseFloor(model, effort)
			if err != nil {
				t.Fatalf("%q: %v", model, err)
			}
			again, err := modelladder.ParseFloor(f.Model(), mustEffort(t, effort.String()))
			if err != nil || again != f {
				t.Errorf("%q at %v: text %q reads back as %+v, %v, want %+v", model, effort, f.Model(), again, err, f)
			}
		}
	}
	if modelladder.EffortUnknown.String() != "unknown" {
		t.Error("an effort not reported is named unknown")
	}
}

func mustEffort(tb testing.TB, s string) modelladder.Effort {
	tb.Helper()
	e, err := modelladder.ParseEffort(s)
	if err != nil {
		tb.Fatal(err)
	}
	return e
}

// AtLeast: a floor is not below another when its family is higher, or equal and its version and
// effort are not lower; a family-only floor is below a versioned one of the same family.
func TestFloorAtLeast(t *testing.T) {
	floor := func(model string, effort modelladder.Effort) modelladder.Floor {
		f, err := modelladder.ParseFloor(model, effort)
		if err != nil {
			t.Fatal(err)
		}
		return f
	}
	for _, tc := range []struct {
		name  string
		f, of modelladder.Floor
		want  bool
	}{
		{"the same floor", floor("opus-5.5", modelladder.Medium), floor("opus-5.5", modelladder.Medium), true},
		{"a higher family", floor("fable", modelladder.Medium), floor("opus-5.5", modelladder.Medium), true},
		{"a lower family", floor("sonnet", modelladder.Max), floor("opus", modelladder.Low), false},
		{"a newer version", floor("opus-5.6", modelladder.Medium), floor("opus-5.5", modelladder.Medium), true},
		{"an older version", floor("opus-5.2", modelladder.Medium), floor("opus-5.5", modelladder.Medium), false},
		{"a versioned floor over a family floor", floor("sonnet-1.0", modelladder.Medium), floor("sonnet", modelladder.Medium), true},
		{"a family floor under a versioned floor", floor("opus", modelladder.Medium), floor("opus-5.5", modelladder.Medium), false},
		{"a lower effort", floor("opus-5.5", modelladder.Low), floor("opus-5.5", modelladder.Medium), false},
		{"a higher effort", floor("opus-5.5", modelladder.High), floor("opus-5.5", modelladder.Medium), true},
		{"no floor is below nothing", modelladder.Floor{}, floor("sonnet", modelladder.Low), false},
	} {
		if got := tc.f.AtLeast(tc.of); got != tc.want {
			t.Errorf("%s: AtLeast = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// The parser never panics and a model it accepts prints back to one that parses to the same.
func FuzzParseModel(f *testing.F) {
	for _, seed := range []string{"claude-opus-5-5", "opus-5.5", "sonnet", "", "claude-opus-5-5[1m]", "[", "claude--"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, in string) {
		m, err := modelladder.ParseModel(in)
		if err != nil {
			return
		}
		again, err := modelladder.ParseModel(m.String())
		if err != nil || again != m {
			t.Fatalf("%q parsed to %+v, which prints %q and parses to %+v, %v", in, m, m.String(), again, err)
		}
	})
}

// Plan 00003 Task 3.2: a floor judges what a session reported: ok, below, or unverified when
// nothing was reported, and an effort or a model not reported or not read is below (D17).
func TestJudge(t *testing.T) {
	floor, err := modelladder.ParseFloor("opus-5.5", modelladder.High)
	if err != nil {
		t.Fatal(err)
	}
	str := func(s string) *string { return &s }
	for name, tc := range map[string]struct {
		model  string
		effort *string
		want   modelladder.Verdict
	}{
		"nothing observed":       {model: "", effort: nil, want: modelladder.Unverified},
		"at the floor":           {model: "claude-opus-5-5", effort: str("high"), want: modelladder.OK},
		"above the floor":        {model: "claude-fable-5-2", effort: str("max"), want: modelladder.OK},
		"a suffixed id":          {model: "claude-opus-5-5[1m]", effort: str("high"), want: modelladder.OK},
		"a lower family":         {model: "claude-sonnet-5-5", effort: str("high"), want: modelladder.Below},
		"a lower version":        {model: "claude-opus-5-4", effort: str("high"), want: modelladder.Below},
		"a lower effort":         {model: "claude-opus-5-5", effort: str("medium"), want: modelladder.Below},
		"no effort reported":     {model: "claude-opus-5-5", effort: nil, want: modelladder.Below},
		"an unread effort":       {model: "claude-opus-5-5", effort: str("ultra"), want: modelladder.Below},
		"a model off the ladder": {model: "gpt-5", effort: str("high"), want: modelladder.Below},
	} {
		if got := modelladder.Judge(floor, tc.model, tc.effort); got != tc.want {
			t.Errorf("%s: %v, want %v", name, got, tc.want)
		}
	}
	if modelladder.Judge(modelladder.Floor{}, "claude-opus-5-5", nil) != modelladder.Below {
		t.Error("a zero floor allows nothing, so a session under it is below")
	}
	for v, want := range map[modelladder.Verdict]string{modelladder.Unverified: "unverified", modelladder.OK: "ok", modelladder.Below: "below"} {
		if v.String() != want {
			t.Errorf("%d reads %q", v, v.String())
		}
	}
}
