package kit

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// dg is the digest-shaped name of the kit a test calls by one hex character: the only directories
// a kit root's pruning treats as kits are named like a digest.
func dg(c string) string { return strings.Repeat(c, 16) }

// pruneRoot makes a kit root holding the kits named by their hex character (see dg), the first
// one's age the oldest, each a minute newer than the one before, with current naming cur; and
// returns the root.
func pruneRoot(t *testing.T, cur string, kits ...string) string {
	t.Helper()
	root := t.TempDir()
	base := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	for i, k := range kits {
		dir := filepath.Join(root, dg(k))
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "f"), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		when := base.Add(time.Duration(i) * time.Minute)
		if err := os.Chtimes(dir, when, when); err != nil {
			t.Fatal(err)
		}
	}
	if cur != "" {
		if err := os.Symlink(dg(cur), filepath.Join(root, "current")); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func noUses() ([]Use, error) { return nil, nil }

func present(t *testing.T, root string) []string {
	t.Helper()
	list, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range list {
		if e.Name() != lockName { // the lock file is the root's own, made by taking the lock
			names = append(names, e.Name())
		}
	}
	return names
}

func TestLockRootIsExclusiveAndReleases(t *testing.T) {
	root := t.TempDir()
	release, err := LockRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := LockRoot(root); !errors.Is(err, ErrRootBusy) {
		t.Fatalf("second lock: %v, want ErrRootBusy", err)
	}
	if err := release(); err != nil {
		t.Fatal(err)
	}
	again, err := LockRoot(root)
	if err != nil {
		t.Fatalf("after release: %v", err)
	}
	if err := again(); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(root, lockName))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("lock file: %v, %v; want mode 0600", info, err)
	}
}

func TestLockRootRefusesALockFileThatIsALink(t *testing.T) {
	root := t.TempDir()
	if err := os.Symlink("elsewhere", filepath.Join(root, lockName)); err != nil {
		t.Fatal(err)
	}
	if _, err := LockRoot(root); err == nil || errors.Is(err, ErrRootBusy) {
		t.Fatalf("a linked lock file: %v, want an error that is not busy", err)
	}
}

func TestPlaceIsRefusedWhileTheRootIsLocked(t *testing.T) {
	k := tempKit(t)
	release, err := LockRoot(filepath.Dir(k.String()))
	if err != nil {
		t.Fatal(err)
	}
	placed, err := Place(k, strings.NewReader("bin"))
	if !errors.Is(err, ErrRootBusy) || placed {
		t.Fatalf("Place under a held lock: placed %v, %v; want ErrRootBusy", placed, err)
	}
	if _, err := os.Lstat(k.String()); err == nil {
		t.Fatal("the kit was placed under a held lock")
	}
	if err := release(); err != nil {
		t.Fatal(err)
	}
	if placed, err := Place(k, strings.NewReader("bin")); err != nil || !placed {
		t.Fatalf("Place after release: placed %v, %v", placed, err)
	}
	requireWhole(t, k)
	// the lock Place took is released: the root can be locked again.
	again, err := LockRoot(filepath.Dir(k.String()))
	if err != nil {
		t.Fatalf("Place left the root locked: %v", err)
	}
	if err := again(); err != nil {
		t.Fatal(err)
	}
}

func TestPruneDryRunListsVerdictsAndChangesNothing(t *testing.T) {
	root := pruneRoot(t, "b", "a", "b", "c", "d")
	before := present(t, root)
	plan, err := Prune(root, false, noUses)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Root != root || len(plan.Verdicts) != 4 || len(plan.Removed) != 0 {
		t.Fatalf("plan %+v", plan)
	}
	if after := present(t, root); !slices.Equal(before, after) {
		t.Fatalf("dry run changed the root: %v -> %v", before, after)
	}
	if _, err := os.Stat(filepath.Join(root, lockName)); err == nil {
		t.Fatal("dry run made the lock file")
	}
}

func TestPruneApplyRemovesExactlyTheRemovable(t *testing.T) {
	// oldest to newest: a b c d e; current c, d is previous, b is in use, a and e are removable.
	root := pruneRoot(t, "c", "a", "b", "c", "d", "e")
	// e is newest, so e is previous; d is removable.
	scan := func() ([]Use, error) { return []Use{{PID: 7, Kit: dg("b")}}, nil }
	plan, err := Prune(root, true, scan)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{dg("a"), dg("d")}; !slices.Equal(plan.Removed, want) {
		t.Fatalf("removed %v, want %v", plan.Removed, want)
	}
	if len(plan.Verdicts) != 5 {
		t.Fatalf("verdicts %v", plan.Verdicts)
	}
	for _, kept := range []string{dg("b"), dg("c"), dg("e"), "current"} {
		if _, err := os.Lstat(filepath.Join(root, kept)); err != nil {
			t.Fatalf("%s: %v", kept, err)
		}
	}
	for _, gone := range []string{dg("a"), dg("d")} {
		if _, err := os.Lstat(filepath.Join(root, gone)); err == nil {
			t.Fatalf("%s is still there", gone)
		}
	}
}

func TestPruneApplyWithAFailingScanRemovesNothing(t *testing.T) {
	root := pruneRoot(t, "c", "a", "b", "c")
	before := present(t, root)
	boom := errors.New("no proc")
	_, err := Prune(root, true, func() ([]Use, error) { return nil, boom })
	if !errors.Is(err, boom) {
		t.Fatalf("err %v, want the scan's", err)
	}
	if after := present(t, root); !slices.Equal(before, after) {
		t.Fatalf("a failed scan changed the root: %v -> %v", before, after)
	}
	if _, err := Prune(root, false, func() ([]Use, error) { return nil, boom }); !errors.Is(err, boom) {
		t.Fatalf("dry run err %v, want the scan's", err)
	}
}

func TestPruneWithoutACurrentErrorsAndRemovesNothing(t *testing.T) {
	root := pruneRoot(t, "", "a", "b", "c")
	before := present(t, root)
	for _, apply := range []bool{false, true} {
		if _, err := Prune(root, apply, noUses); !errors.Is(err, ErrUnjudgeable) {
			t.Fatalf("apply %v: err %v, want ErrUnjudgeable", apply, err)
		}
	}
	if after := present(t, root); !slices.Equal(before, after) {
		t.Fatalf("changed: %v -> %v", before, after)
	}
}

func TestPruneWithADanglingCurrentErrorsAndRemovesNothing(t *testing.T) {
	root := pruneRoot(t, "zzz", "a", "b", "c")
	if _, err := Prune(root, true, noUses); !errors.Is(err, ErrUnjudgeable) {
		t.Fatalf("err %v, want ErrUnjudgeable", err)
	}
	for _, k := range []string{dg("a"), dg("b"), dg("c")} {
		if _, err := os.Stat(filepath.Join(root, k)); err != nil {
			t.Fatal(err)
		}
	}
}

func TestPruneReadsAnAbsoluteCurrent(t *testing.T) {
	root := pruneRoot(t, "", "a", "b", "c")
	if err := os.Symlink(filepath.Join(root, dg("c")), filepath.Join(root, "current")); err != nil {
		t.Fatal(err)
	}
	plan, err := Prune(root, true, noUses)
	if err != nil || !slices.Equal(plan.Removed, []string{dg("a")}) {
		t.Fatalf("plan %+v, %v; want a removed", plan, err)
	}
}

func TestPruneApplyOnAHeldLockIsBusyAndRemovesNothing(t *testing.T) {
	root := pruneRoot(t, "c", "a", "b", "c")
	release, err := LockRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	before := present(t, root)
	if _, err := Prune(root, true, noUses); !errors.Is(err, ErrRootBusy) {
		t.Fatalf("err %v, want ErrRootBusy", err)
	}
	if after := present(t, root); !slices.Equal(before, after) {
		t.Fatalf("changed: %v -> %v", before, after)
	}
	if err := release(); err != nil {
		t.Fatal(err)
	}
}

func TestPruneNeverTreatsStagingLockLinksOrDotNamesAsKits(t *testing.T) {
	root := pruneRoot(t, "c", "a", "b", "c")
	for _, d := range []string{"x.assembling", ".hidden"} {
		if err := os.Mkdir(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(dg("a"), filepath.Join(root, "alias")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "plain"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	plan, err := Prune(root, true, noUses)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Verdicts) != 3 {
		t.Fatalf("verdicts %v, want the three kits only", plan.Verdicts)
	}
	if !slices.Equal(plan.Removed, []string{dg("a")}) {
		t.Fatalf("removed %v, want a", plan.Removed)
	}
	for _, kept := range []string{"x.assembling", ".hidden", "alias", "plain", lockName, "current", dg("b"), dg("c")} {
		if _, err := os.Lstat(filepath.Join(root, kept)); err != nil {
			t.Fatalf("%s: %v", kept, err)
		}
	}
}

func TestPruneApplyWithOnlyCurrentRemovesNothing(t *testing.T) {
	root := pruneRoot(t, "a", "a")
	plan, err := Prune(root, true, noUses)
	if err != nil || len(plan.Removed) != 0 {
		t.Fatalf("plan %+v, %v", plan, err)
	}
	if _, err := os.Stat(filepath.Join(root, dg("a"))); err != nil {
		t.Fatal(err)
	}
}

func TestPruneAUseNamingAKitNotInTheRootChangesNothing(t *testing.T) {
	root := pruneRoot(t, "c", "a", "b", "c")
	scan := func() ([]Use, error) { return []Use{{PID: 1, Kit: "ghost"}}, nil }
	plan, err := Prune(root, true, scan)
	if err != nil || !slices.Equal(plan.Removed, []string{dg("a")}) {
		t.Fatalf("plan %+v, %v; want only a removed", plan, err)
	}
	if _, err := os.Stat(filepath.Join(root, "ghost")); err == nil {
		t.Fatal("ghost appeared")
	}
}

func TestPruneCatchesCurrentMovedAfterTheVerdict(t *testing.T) {
	root := pruneRoot(t, "c", "a", "b", "c")
	scan := func() ([]Use, error) {
		// the swap lands between the look and the removal: current now names a, a removable kit.
		if err := os.Remove(filepath.Join(root, "current")); err != nil {
			t.Error(err)
		}
		if err := os.Symlink(dg("a"), filepath.Join(root, "current")); err != nil {
			t.Error(err)
		}
		return nil, nil
	}
	plan, err := Prune(root, true, scan)
	if err == nil || !strings.Contains(err.Error(), dg("a")) {
		t.Fatalf("err %v, want one naming the kit a", err)
	}
	if len(plan.Removed) != 0 {
		t.Fatalf("removed %v after current moved", plan.Removed)
	}
	for _, k := range []string{dg("a"), dg("b"), dg("c")} {
		if _, err := os.Stat(filepath.Join(root, k)); err != nil {
			t.Fatalf("%s: %v", k, err)
		}
	}
}

func TestPruneStopsAtTheFirstRemovalFailure(t *testing.T) {
	root := pruneRoot(t, "d", "a", "b", "c", "d", "e")
	// removable: a, b, c. Make a unremovable: a read-only directory that holds a file.
	if os.Geteuid() == 0 {
		t.Skip("root removes read-only directories")
	}
	aside := filepath.Join(root, "."+dg("a")+".removing")
	if err := os.Chmod(filepath.Join(root, dg("a")), 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(aside, 0o755); err != nil {
			t.Error(err)
		}
	})
	plan, err := Prune(root, true, noUses)
	if err == nil || !strings.Contains(err.Error(), dg("a")) {
		t.Fatalf("err %v, want one naming a", err)
	}
	if len(plan.Removed) != 0 || len(plan.Verdicts) != 5 {
		t.Fatalf("plan %+v", plan)
	}
	if _, err := os.Stat(filepath.Join(root, dg("b"))); err != nil {
		t.Fatalf("b was removed after a failed: %v", err)
	}
}
