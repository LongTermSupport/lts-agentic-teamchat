package wiring

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"sync"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/testfiles"
)

// The end-to-end tests run this package's own test binary as teamchat, agent and the fake claude,
// once per verb they run. The binary go-qa runs is instrumented for coverage of the whole module,
// which a child never reports, so the children are one build of the same package without it: the
// race detector stays (it is what the children are checked under), the counters go (issue 108,
// item 3).
var (
	helperOnce sync.Once
	helperDir  string
	helperPath string
	helperErr  error
)

// helperBinary is the helper binary, opened, built the first time it is asked for.
func helperBinary(tb testing.TB) *os.File {
	tb.Helper()
	helperOnce.Do(func() { helperPath, helperErr = buildHelper() })
	if helperErr != nil {
		tb.Fatal(helperErr)
	}
	return testfiles.Open(tb, filepath.Dir(helperPath), filepath.Base(helperPath))
}

// buildHelper builds the package's test binary without coverage, with the race detector when the
// running binary has it.
func buildHelper() (string, error) {
	dir, err := os.MkdirTemp("", "wiring-helper-")
	if err != nil {
		return "", err
	}
	helperDir = dir
	out := filepath.Join(dir, "helper.test")
	args := []string{"test", "-c", "-o", out}
	if builtWithRace() {
		args = append(args, "-race")
	}
	args = append(args, ".")
	text, err := execx.Combined(context.Background(), execx.OS{}, execx.Cmd{Name: "go", Args: args})
	if err != nil {
		return "", fmt.Errorf("build the helper binary: %w: %s", err, text)
	}
	return out, nil
}

// builtWithRace is whether this test binary was built with the race detector.
func builtWithRace() bool {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return false
	}
	for _, s := range info.Settings {
		if s.Key == "-race" {
			return s.Value == "true"
		}
	}
	return false
}

// removeHelper removes the helper binary's directory, after the tests have run.
func removeHelper() error {
	if helperDir == "" {
		return nil
	}
	return os.RemoveAll(helperDir)
}
