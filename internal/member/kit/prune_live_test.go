package kit

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// A kit a running link names by its command line survives an apply, end to end: a real kit root, the
// scanner reading a /proc tree in which the link of one old kit and the keeper of another run, and
// Prune over both. The kits are, oldest first, d1 (the link runs from it), d2 (nothing runs from it),
// d3 (the one step back) and d4 (current); only d2 may go.
func TestPruneApplyKeepsAKitNamedByARunningLinksCommandLine(t *testing.T) {
	root := pruneRoot(t, "4", "1", "2", "3", "4")
	p := proc(map[string][2][]byte{
		"301": {nul("HOME=/root"), nul(filepath.Join(root, dg("1"), "bin", "teamchat"), "link", "--run", "/run/x")},
		"302": {nul("PATH=/usr/bin", "TEAMCHAT_KIT="+filepath.Join(root, dg("4"))), nul("sleep", "1")},
	})
	plan, err := Prune(root, true, func() ([]Use, error) { return ScanUses(p, root) })
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(plan.Removed, []string{dg("2")}) {
		t.Fatalf("removed %v, want only d2", plan.Removed)
	}
	for _, kit := range []string{dg("1"), dg("3"), dg("4")} {
		if _, err := os.Stat(filepath.Join(root, kit)); err != nil {
			t.Errorf("the kit %s did not survive: %v", kit, err)
		}
	}
	if _, err := os.Stat(filepath.Join(root, dg("2"))); !os.IsNotExist(err) {
		t.Errorf("d2 should be gone, stat err %v", err)
	}
}
