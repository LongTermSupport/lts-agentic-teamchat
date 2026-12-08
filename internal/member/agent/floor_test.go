package agent

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/exits"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/modelladder"
)

// Plan 00003 Task 2.2: with a floor in the launch frame, a claude launch is pinned at the floor
// unless its command or its environment already names a model or effort, which is held to the
// floor: one below it, or one that cannot be read, is a refused launch. With no floor nothing is
// appended and nothing is read.

func floorOf(t *testing.T, model string, effort modelladder.Effort) *modelladder.Floor {
	t.Helper()
	f, err := modelladder.ParseFloor(model, effort)
	if err != nil {
		t.Fatal(err)
	}
	return &f
}

// withFloor is newFacts with a floor, a command line and an environment.
func withFloor(t *testing.T, f *modelladder.Floor, cmd []string, env map[string]string) *facts {
	t.Helper()
	x := newFacts(t)
	x.f.Floor, x.f.Cmd = f, cmd
	x.f.Getenv = func(name string) string { return env[name] }
	return x
}

func TestNoFloorAppendsAndReadsNothing(t *testing.T) {
	x := newFacts(t)
	// Neither Cmd nor Getenv is set: a launch that read either would panic.
	l, err := x.prepare()
	if err != nil || !slices.Equal(l.Args, x.tail()) {
		t.Fatalf("Prepare = %+v, %v", l, err)
	}
}

func TestAFloorPinsTheModelAndEffortWhenNothingNamesThem(t *testing.T) {
	x := withFloor(t, floorOf(t, "opus-5.5", modelladder.Medium), []string{"claude"}, nil)
	l, err := x.prepare()
	if err != nil {
		t.Fatal(err)
	}
	want := append(x.tail(), "--model", "claude-opus-5-5", "--effort", "medium")
	if !slices.Equal(l.Args, want) {
		t.Errorf("args %q, want %q", l.Args, want)
	}
}

func TestAFamilyFloorPinsTheFamilyAlone(t *testing.T) {
	x := withFloor(t, floorOf(t, "sonnet", modelladder.High), []string{"claude"}, nil)
	l, err := x.prepare()
	if err != nil {
		t.Fatal(err)
	}
	want := append(x.tail(), "--model", "sonnet", "--effort", "high")
	if !slices.Equal(l.Args, want) {
		t.Errorf("args %q, want %q", l.Args, want)
	}
}

// A model or effort the command or the environment names, at or above the floor, stands: it is not
// pinned over, and the half that is not named is still pinned.
func TestANamedModelOrEffortAtTheFloorStands(t *testing.T) {
	floor := floorOf(t, "opus-5.5", modelladder.Medium)
	for _, tc := range []struct {
		name string
		cmd  []string
		env  map[string]string
		want []string
	}{
		{"a model flag", []string{"claude", "--model", "claude-opus-5-6"}, nil, []string{"--effort", "medium"}},
		{"a model flag with =", []string{"claude", "--model=claude-fable-5-2"}, nil, []string{"--effort", "medium"}},
		{"an effort flag", []string{"claude", "--effort", "max"}, nil, []string{"--model", "claude-opus-5-5"}},
		{"both flags", []string{"claude", "--model", "opus-5.5", "--effort=high"}, nil, nil},
		{"a model in the environment", []string{"claude"}, map[string]string{"ANTHROPIC_MODEL": "claude-opus-5-5"}, []string{"--effort", "medium"}},
		{"an effort in the environment", []string{"claude"}, map[string]string{"CLAUDE_CODE_EFFORT_LEVEL": "high"}, []string{"--model", "claude-opus-5-5"}},
	} {
		x := withFloor(t, floor, tc.cmd, tc.env)
		l, err := x.prepare()
		if err != nil {
			t.Errorf("%s: %v", tc.name, err)
			continue
		}
		if want := append(x.tail(), tc.want...); !slices.Equal(l.Args, want) {
			t.Errorf("%s: args %q, want %q", tc.name, l.Args, want)
		}
	}
}

// A model or effort below the floor, or one that cannot be read, in the command or the
// environment, refuses the launch with the launch code and names the floor.
func TestANamedModelOrEffortBelowTheFloorRefusesTheLaunch(t *testing.T) {
	floor := floorOf(t, "opus-5.5", modelladder.Medium)
	for _, tc := range []struct {
		name string
		cmd  []string
		env  map[string]string
	}{
		{"a model flag below", []string{"claude", "--model", "claude-sonnet-5-5"}, nil},
		{"an older version", []string{"claude", "--model=claude-opus-5-2"}, nil},
		{"an unknown model", []string{"claude", "--model", "mystery-1"}, nil},
		{"a model flag with no value", []string{"claude", "--model"}, nil},
		{"a model in the environment below", []string{"claude"}, map[string]string{"ANTHROPIC_MODEL": "claude-haiku-5-5"}},
		{"an unknown model in the environment", []string{"claude"}, map[string]string{"ANTHROPIC_MODEL": "mystery-1"}},
		{"an effort flag below", []string{"claude", "--effort", "low"}, nil},
		{"an unknown effort", []string{"claude", "--effort=ultra"}, nil},
		{"an effort in the environment below", []string{"claude"}, map[string]string{"CLAUDE_CODE_EFFORT_LEVEL": "low"}},
		{"a flag that meets beside an environment below", []string{"claude", "--model", "claude-opus-5-5"}, map[string]string{"ANTHROPIC_MODEL": "claude-sonnet-5-5"}},
	} {
		x := withFloor(t, floor, tc.cmd, tc.env)
		_, err := x.prepare()
		e, ok := errors.AsType[*exits.Error](err)
		if !ok || e.Code != exits.CodeLaunch {
			t.Errorf("%s: error %v, want a launch refusal", tc.name, err)
			continue
		}
		if !strings.Contains(e.Message, "launch is refused") || !strings.Contains(e.Message, "opus-5.5") {
			t.Errorf("%s: the message %q does not say the launch is refused or name the floor", tc.name, e.Message)
		}
		if len(x.written) != 0 {
			t.Errorf("%s: a refused launch wrote %q", tc.name, x.written)
		}
	}
}
