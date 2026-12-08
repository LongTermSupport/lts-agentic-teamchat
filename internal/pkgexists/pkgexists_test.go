package pkgexists

import (
	"fmt"
	"runtime/debug"
	"strings"
	"testing"
)

// recorder is a test that records what it is told, so the check is shown to fail.
type recorder struct{ errs []string }

func (r *recorder) Helper() {}

func (r *recorder) Errorf(format string, args ...any) {
	r.errs = append(r.errs, fmt.Sprintf(format, args...))
}

func module(t *testing.T) string {
	t.Helper()
	bi, ok := debug.ReadBuildInfo()
	if !ok || bi.Main.Path == "" {
		t.Fatal("the test binary carries no main module path")
	}
	return bi.Main.Path
}

// A path that is a package passes: the standard library's, this module's own, and a package of
// another module this one requires.
func TestNamedPassesPackagesThatExist(t *testing.T) {
	var r recorder
	Named(&r, "strings", "net/http", module(t)+"/internal/pkgexists", "github.com/LongTermSupport/lts-agentic-go-kit/execx")
	if len(r.errs) != 0 {
		t.Errorf("a package that exists was refused: %q", r.errs)
	}
}

// The check can fail: each path no package answers to is reported by name, a path the project
// once had included.
func TestNamedFailsForEachPathThatIsNoPackage(t *testing.T) {
	missing := []string{"internal/systemd", module(t) + "/internal/nosuchpackage", "teamchat/host", "github.com/LongTermSupport/lts-agentic-go-kit/nosuchpackage"}
	var r recorder
	Named(&r, append([]string{"strings"}, missing...)...)
	if len(r.errs) != len(missing) {
		t.Fatalf("%d paths reported, want %d: %q", len(r.errs), len(missing), r.errs)
	}
	for i, p := range missing {
		if !strings.Contains(r.errs[i], p) {
			t.Errorf("report %d does not name %q: %q", i, p, r.errs[i])
		}
	}
}

// A directory that holds no package, only packages below it, is no package.
func TestNamedFailsForADirectoryThatHoldsNoPackage(t *testing.T) {
	var r recorder
	Named(&r, module(t)+"/internal")
	if len(r.errs) != 1 {
		t.Errorf("a directory with no Go files of its own: %q", r.errs)
	}
}
