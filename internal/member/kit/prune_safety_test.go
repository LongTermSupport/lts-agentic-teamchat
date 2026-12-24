package kit

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
)

// aside is the name a kit is moved to before it is removed.
func aside(root, kit string) string { return filepath.Join(root, "."+kit+".removing") }

func TestPruneOnlyEverListsDigestNamedDirectories(t *testing.T) {
	root := pruneRoot(t, "c", "a", "b", "c")
	for _, d := range []string{"lost+found", "backup", "d1", strings.ToUpper(dg("a")), strings.Repeat("a", 65)} {
		if err := os.Mkdir(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	plan, err := Prune(root, true, noUses)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Verdicts) != 3 || !slices.Equal(plan.Removed, []string{dg("a")}) {
		t.Fatalf("plan %+v, want the three digest-named kits judged and only a removed", plan)
	}
	for _, d := range []string{"lost+found", "backup", "d1", strings.ToUpper(dg("a")), strings.Repeat("a", 65)} {
		if _, err := os.Stat(filepath.Join(root, d)); err != nil {
			t.Errorf("%s is not a kit and must stay: %v", d, err)
		}
	}
}

func TestPruneRefusesARootThatIsNotAbsoluteAndCleansTheOneItTakes(t *testing.T) {
	root := pruneRoot(t, "c", "a", "b", "c")
	for _, apply := range []bool{false, true} {
		if _, err := Prune("kit/root", apply, noUses); err == nil || !strings.Contains(err.Error(), "absolute") {
			t.Fatalf("apply %v: a relative root was accepted", apply)
		}
	}
	plan, err := Prune(root+"/", true, noUses)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Root != root || !slices.Equal(plan.Removed, []string{dg("a")}) {
		t.Fatalf("plan %+v, want root %q cleaned and a removed", plan, root)
	}
}

func TestScanUsesAtEverySpellingFindsUsesUnderTheLinkAndTheResolvedPath(t *testing.T) {
	resolved := t.TempDir()
	link := filepath.Join(t.TempDir(), "kit")
	if err := os.Symlink(resolved, link); err != nil {
		t.Fatal(err)
	}
	p := proc(map[string][2][]byte{
		"30": {nul("A=1"), nul(filepath.Join(resolved, dg("c"), "bin", "x"), filepath.Join(link, dg("c"), "bin", "y"))},
		"20": {nul("TEAMCHAT_KIT=" + filepath.Join(link, dg("b"))), nul("sleep")},
		"10": {nul("A=1"), nul(filepath.Join(resolved, dg("a"), "bin", "x"))},
		"40": {nul("A=1"), nul("/elsewhere/" + dg("d"))},
	})
	got, err := ScanUsesAtEverySpelling(p, link+"/")
	if err != nil {
		t.Fatal(err)
	}
	want := []Use{{10, dg("a")}, {20, dg("b")}, {30, dg("c")}}
	if !slices.Equal(got, want) {
		t.Fatalf("uses %v, want %v", got, want)
	}
	again, err := ScanUsesAtEverySpelling(p, resolved)
	if err != nil || !slices.Equal(again, []Use{{10, dg("a")}, {30, dg("c")}}) {
		t.Fatalf("the resolved root alone: %v, %v", again, err)
	}
}

func TestScanUsesAtEverySpellingFailsForARootItCannotResolve(t *testing.T) {
	if _, err := ScanUsesAtEverySpelling(proc(nil), filepath.Join(t.TempDir(), "gone")); err == nil {
		t.Fatal("a root that does not resolve was scanned as if it had no uses")
	}
	if _, err := ScanUsesAtEverySpelling(proc(nil), "relative"); err == nil {
		t.Fatal("a relative root was scanned")
	}
}

func TestPruneCatchesCurrentMovedBetweenTheLookAndTheRenameAndPutsTheKitBack(t *testing.T) {
	root := pruneRoot(t, "c", "a", "b", "c")
	was := renameKit
	t.Cleanup(func() { renameKit = was })
	renameKit = func(from, to string) error {
		// the swap lands after the last look and before the rename.
		if err := os.Remove(filepath.Join(root, "current")); err != nil {
			t.Error(err)
		}
		if err := os.Symlink(dg("a"), filepath.Join(root, "current")); err != nil {
			t.Error(err)
		}
		return was(from, to)
	}
	plan, err := Prune(root, true, noUses)
	if err == nil || !strings.Contains(err.Error(), dg("a")) {
		t.Fatalf("err %v, want one naming the kit a", err)
	}
	if len(plan.Removed) != 0 {
		t.Fatalf("removed %v after current moved", plan.Removed)
	}
	if _, err := os.Stat(filepath.Join(root, dg("a"), "f")); err != nil {
		t.Fatalf("the kit a is not whole again: %v", err)
	}
	if _, err := os.Lstat(aside(root, dg("a"))); err == nil {
		t.Fatal("the kit was left under its removing name")
	}
}

func TestPruneLeavesTheKitAsideWhenItsRemovalFailsAndTheNextApplyFinishesIt(t *testing.T) {
	root := pruneRoot(t, "d", "a", "b", "c", "d", "e")
	boom := errors.New("device busy")
	was := removeKit
	t.Cleanup(func() { removeKit = was })
	removeKit = func(string) error { return boom }
	plan, err := Prune(root, true, noUses)
	if !errors.Is(err, boom) || len(plan.Removed) != 0 {
		t.Fatalf("plan %+v, %v; want the removal's failure with nothing removed", plan, err)
	}
	if _, err := os.Stat(aside(root, dg("a"))); err != nil {
		t.Fatalf("the half-removed kit is not under its removing name: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(root, dg("a"))); err == nil {
		t.Fatal("the kit is still under its own name after a failed removal")
	}
	removeKit = func(string) error { return nil }
	dry, err := Prune(root, false, noUses)
	if err != nil || len(dry.Verdicts) != 4 || len(dry.Cleaned) != 0 {
		t.Fatalf("dry run %+v, %v; the leftover is no kit and a dry run does not touch it", dry, err)
	}
	removeKit = was
	if _, err := os.Stat(aside(root, dg("a"))); err != nil {
		t.Fatalf("a dry run touched the leftover: %v", err)
	}
	next, err := Prune(root, true, noUses)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"." + dg("a") + ".removing"}; !slices.Equal(next.Cleaned, want) {
		t.Fatalf("cleaned %v, want %v", next.Cleaned, want)
	}
	if _, err := os.Lstat(aside(root, dg("a"))); err == nil {
		t.Fatal("the leftover is still there")
	}
	if slices.Contains(next.Removed, "."+dg("a")+".removing") || slices.Contains(next.Removed, dg("a")) {
		t.Fatalf("the leftover counted as a kit removed: %v", next.Removed)
	}
}

func TestPruneApplyOnlyFinishesLeftoversNamedLikeARemovedKit(t *testing.T) {
	root := pruneRoot(t, "c", "a", "b", "c")
	for _, d := range []string{aside(root, dg("e")), filepath.Join(root, ".foo.removing"), filepath.Join(root, ".hidden")} {
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	plan, err := Prune(root, true, noUses)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"." + dg("e") + ".removing"}; !slices.Equal(plan.Cleaned, want) {
		t.Fatalf("cleaned %v, want %v", plan.Cleaned, want)
	}
	for _, kept := range []string{".foo.removing", ".hidden"} {
		if _, err := os.Stat(filepath.Join(root, kept)); err != nil {
			t.Errorf("%s is not ours to remove: %v", kept, err)
		}
	}
}

func TestPruneRefusesAKitOnAnotherDeviceThanTheRoot(t *testing.T) {
	for _, tc := range []struct{ name, where string }{
		{"the kit directory", dg("a")},
		{"a directory inside the kit", "sub"},
	} {
		t.Run(tc.name, func(t *testing.T) { refusesAKitOnAnotherDevice(t, tc.where) })
	}
}

// refusesAKitOnAnotherDevice makes the path named where (by its last element) look like another
// device and expects an apply to refuse the oldest kit and touch nothing.
func refusesAKitOnAnotherDevice(t *testing.T, where string) {
	t.Helper()
	root := pruneRoot(t, "c", "a", "b", "c")
	if err := os.Mkdir(filepath.Join(root, dg("a"), "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	// the new entry made the kit's mtime new; it is the oldest kit again.
	old := time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC)
	if err := os.Chtimes(filepath.Join(root, dg("a")), old, old); err != nil {
		t.Fatal(err)
	}
	was := deviceOf
	t.Cleanup(func() { deviceOf = was })
	deviceOf = func(path string) (uint64, error) {
		if filepath.Base(path) == where {
			return 2, nil
		}
		return 1, nil
	}
	plan, err := Prune(root, true, noUses)
	if err == nil || !strings.Contains(err.Error(), dg("a")) {
		t.Fatalf("err %v, want one naming the kit a", err)
	}
	if len(plan.Removed) != 0 {
		t.Fatalf("removed %v", plan.Removed)
	}
	if _, err := os.Stat(filepath.Join(root, dg("a"), "f")); err != nil {
		t.Fatalf("the kit was touched: %v", err)
	}
}

func TestPruneFailsWhenADeviceCannotBeLookedUp(t *testing.T) {
	root := pruneRoot(t, "c", "a", "b", "c")
	boom := errors.New("no stat")
	was := deviceOf
	t.Cleanup(func() { deviceOf = was })
	deviceOf = func(string) (uint64, error) { return 0, boom }
	if _, err := Prune(root, true, noUses); !errors.Is(err, boom) {
		t.Fatalf("err %v, want the lookup's", err)
	}
	if _, err := os.Stat(filepath.Join(root, dg("a"), "f")); err != nil {
		t.Fatalf("the kit was touched: %v", err)
	}
}

func TestDeviceOfNamesTheDeviceOfARealDirectory(t *testing.T) {
	dir := t.TempDir()
	a, err := deviceOf(dir)
	if err != nil {
		t.Fatal(err)
	}
	b, err := deviceOf(filepath.Join(dir, "."))
	if err != nil || a != b {
		t.Fatalf("devices %d, %d, %v", a, b, err)
	}
	if _, err := deviceOf(filepath.Join(dir, "gone")); err == nil {
		t.Fatal("a missing path has a device")
	}
}

func TestLockRootBusyTellsWhatToDo(t *testing.T) {
	root := t.TempDir()
	release, err := LockRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := release(); err != nil {
			t.Error(err)
		}
	}()
	_, err = LockRoot(root)
	if !errors.Is(err, ErrRootBusy) {
		t.Fatalf("err %v", err)
	}
	for _, want := range []string{"is locked by another process (a place or a prune is running)", "run it again when that ends"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("err %q lacks %q", err, want)
		}
	}
}

func TestLockRootRefusesALockFileThatIsNotARegularFile(t *testing.T) {
	root := t.TempDir()
	if err := syscall.Mkfifo(filepath.Join(root, lockName), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := LockRoot(root)
	if err == nil || errors.Is(err, ErrRootBusy) || !strings.Contains(err.Error(), "not ours") {
		t.Fatalf("a lock file that is a pipe: %v, want an error saying it is not ours", err)
	}
}

func TestLockRootRefusesALockFileSomeoneElseOwns(t *testing.T) {
	root := t.TempDir()
	was := lockOwner
	t.Cleanup(func() { lockOwner = was })
	lockOwner = func() int { return os.Geteuid() + 1 }
	_, err := LockRoot(root)
	if err == nil || errors.Is(err, ErrRootBusy) || !strings.Contains(err.Error(), "not ours") {
		t.Fatalf("a lock file of another owner: %v, want an error saying it is not ours", err)
	}
}

// A leftover removing directory is held to the mount-point rule as a kit is: one on another device
// than the root (or with such a directory inside) is refused and left whole.
func TestPruneRefusesALeftoverOnAnotherDeviceThanTheRoot(t *testing.T) {
	root := pruneRoot(t, "c", "a", "b", "c")
	left := aside(root, dg("e"))
	if err := os.MkdirAll(filepath.Join(left, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	was := deviceOf
	t.Cleanup(func() { deviceOf = was })
	deviceOf = func(path string) (uint64, error) {
		if filepath.Base(path) == "sub" {
			return 2, nil
		}
		return 1, nil
	}
	plan, err := Prune(root, true, noUses)
	if err == nil || !strings.Contains(err.Error(), left) {
		t.Fatalf("err %v, want one naming %s", err, left)
	}
	if len(plan.Cleaned) != 0 || len(plan.Removed) != 0 {
		t.Fatalf("plan %+v, want nothing cleaned or removed", plan)
	}
	if _, err := os.Stat(filepath.Join(left, "sub")); err != nil {
		t.Fatalf("the leftover was touched: %v", err)
	}
}

// A leftover that cannot be removed stops the apply, and the error names its path and says what to do.
func TestPruneUndeletableLeftoverSaysWhatToDo(t *testing.T) {
	root := pruneRoot(t, "c", "a", "b", "c")
	left := aside(root, dg("e"))
	if err := os.Mkdir(left, 0o755); err != nil {
		t.Fatal(err)
	}
	boom := errors.New("device busy")
	was := removeKit
	t.Cleanup(func() { removeKit = was })
	removeKit = func(string) error { return boom }
	_, err := Prune(root, true, noUses)
	if !errors.Is(err, boom) {
		t.Fatalf("err %v, want the removal's failure", err)
	}
	for _, want := range []string{left, "remove it by hand", "run the prune again"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q lacks %q", err, want)
		}
	}
}
