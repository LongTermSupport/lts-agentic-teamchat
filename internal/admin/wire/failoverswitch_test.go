package wire

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// Issue 175, E of the Task 4.1 repeat review: the coordinator failover ships off, and the host's switch
// is set only on the owner's word. No file the repository ships may set it on: the one place that
// names the value to set is the owner's page, which says to set it only when the owner has said so.
// The sweep is a class detector (a file anywhere in the tree), proved on a planted defect first.

// switchOn is the failover switch set to its on value, as an assignment in a unit, a script, a
// workflow, a configuration file or a shell line.
var switchOn = regexp.MustCompile(`TEAMCHAT_FAILOVER["']?\s*[=:]\s*["']?1\b`)

// ownersPage is the one file that may spell the switch on: it tells the owner how to set it.
const ownersPage = "docs/coordinator-failover.md"

// shipped is the files under root that set the switch on, except the allowed ones: tests, the
// plans and their journals, the daemon's and the repository's own tooling are not shipped.
func shipped(t *testing.T, root string, allowed ...string) []string {
	t.Helper()
	skip := []string{".git", ".claude", "untracked", "CLAUDE", "node_modules"}
	var found []string
	tree, err := os.OpenRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if cerr := tree.Close(); cerr != nil {
			t.Error(cerr)
		}
	}()
	fsys := tree.FS()
	err = fs.WalkDir(fsys, ".", func(rel string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if slices.Contains(skip, rel) {
				return fs.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() || slices.Contains(allowed, rel) || strings.HasSuffix(rel, "_test.go") {
			return nil
		}
		raw, rerr := fs.ReadFile(fsys, rel)
		if rerr != nil {
			return rerr
		}
		if bytes.IndexByte(raw, 0) < 0 && switchOn.Match(raw) {
			found = append(found, rel)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func TestTheSweepFindsAFileThatSetsTheFailoverSwitchOn(t *testing.T) {
	root := t.TempDir()
	write := func(rel, body string) {
		t.Helper()
		full := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("units/teamchat-health.service", "[Service]\nEnvironment=TEAMCHAT_FAILOVER=1\n")
	write("ci/run.yml", "env:\n  TEAMCHAT_FAILOVER: \"1\"\n")
	write("scripts/up.sh", "export TEAMCHAT_FAILOVER=1\n")
	write("internal/x/x.go", "const FailoverEnv = \"TEAMCHAT_FAILOVER\"\nconst FailoverOn = \"1\"\n")
	write("units/off.service", "Environment=TEAMCHAT_FAILOVER=0\n")
	write("docs/coordinator-failover.md", "pass `TEAMCHAT_FAILOVER=1` only when the owner has said so\n")
	write("internal/x/x_test.go", "t.Setenv(\"TEAMCHAT_FAILOVER\", \"1\")\nx := \"TEAMCHAT_FAILOVER=1\"\n")
	write("CLAUDE/Plan/p/PLAN.md", "TEAMCHAT_FAILOVER=1\n")
	got := shipped(t, root, ownersPage)
	slices.Sort(got)
	if want := []string{"ci/run.yml", "scripts/up.sh", "units/teamchat-health.service"}; !slices.Equal(got, want) {
		t.Fatalf("the sweep found %v, want %v", got, want)
	}
}

func TestNoShippedFileSetsTheFailoverSwitchOn(t *testing.T) {
	if got := shipped(t, "../../..", ownersPage); len(got) != 0 {
		t.Fatalf("the failover switch is set on in %v: it ships off until the owner approves it", got)
	}
}
