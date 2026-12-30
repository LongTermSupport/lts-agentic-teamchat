package rules

import (
	"runtime"
	"strings"
	"testing"
)

// A gate run on a Go other than the one go.mod pins is red on tests that are green in CI, and a
// reader taught to skip that red skips the next one too. `toolchain` in go.mod is only a minimum, so
// a newer Go on the PATH runs the module unchanged; the rule is that the Go running this test is the
// pinned one, and its message is the command that makes it so.
func TestPinnedToolchainReadsGoMod(t *testing.T) {
	cases := map[string]struct {
		gomod string
		want  string
		ok    bool
	}{
		"the line":        {"module m\n\ngo 1.26.0\n\ntoolchain go1.26.12\n", "go1.26.12", true},
		"after a require": {"module m\ngo 1.26.0\nrequire x v1\ntoolchain go1.26.1\n", "go1.26.1", true},
		"indented":        {"module m\n  toolchain go1.26.3  \n", "go1.26.3", true},
		"none":            {"module m\n\ngo 1.26.0\n", "", false},
		"a comment":       {"module m\n// toolchain go1.26.3\n", "", false},
		"a name only":     {"module m\ntoolchain\n", "", false},
	}
	for name, c := range cases {
		got, ok := pinnedToolchain(c.gomod)
		if got != c.want || ok != c.ok {
			t.Errorf("%s: pinnedToolchain = %q, %v; want %q, %v", name, got, ok, c.want, c.ok)
		}
	}
}

func TestTheGateRunsOnTheToolchainGoModPins(t *testing.T) {
	want, ok := pinnedToolchain(readGoMod(t))
	if !ok {
		t.Fatal("go.mod at the module root names no toolchain line, so no Go is pinned for the gate to run on")
	}
	if got := runtime.Version(); got != want {
		t.Fatal(toolchainAdvice(want, got))
	}
}

func TestTheToolchainRuleNamesTheCommand(t *testing.T) {
	if !strings.Contains(toolchainAdvice("go1.26.12", "go1.27.5"), "GOTOOLCHAIN=go1.26.12 go -C qa tool go-qa") {
		t.Fatal("the advice does not name the pinned command")
	}
}
