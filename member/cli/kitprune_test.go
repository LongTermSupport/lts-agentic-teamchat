package cli

import (
	"errors"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/term"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/kit"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
)

// prunedKits is what a faked kit pruning was asked, and what it answers.
type prunedKits struct {
	root  string
	apply bool
	calls int
}

func fakePruning(t *testing.T, plan kit.Plan, fail error) *prunedKits {
	t.Helper()
	got := &prunedKits{}
	fakeOtherNamespaces(t, 0, nil)
	was := pruneKits
	t.Cleanup(func() { pruneKits = was })
	pruneKits = func(root string, apply bool) (kit.Plan, error) {
		got.root, got.apply = root, apply
		got.calls++
		return plan, fail
	}
	return got
}

var prunePlan = kit.Plan{
	Root: "/r",
	Verdicts: []kit.Verdict{
		{Kit: "d1", Keep: kit.Removable},
		{Kit: "d2", Keep: kit.InUse, Why: "2 running process(es) name it", PIDs: []int{41, 42}},
		{Kit: "d3", Keep: kit.Previous, Why: "kept to roll back to"},
		{Kit: "d4", Keep: kit.Current, Why: "the root's current link names it"},
	},
}

// `kit prune` alone only lists: it names every kit with its verdict and why, the processes that hold
// an in-use kit, and changes nothing.
func TestKitPruneListsByDefault(t *testing.T) {
	got := fakePruning(t, prunePlan, nil)
	var w world
	if code := w.run(digest, "kit", "prune"); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, w.err.String())
	}
	if got.calls != 1 || got.apply || got.root != paths.HostKitRoot {
		t.Fatalf("asked %+v, want one dry look at the host kit root", got)
	}
	want := "d1\tremovable\t\n" +
		"d2\tin use\t2 running process(es) name it\tpids 41,42\n" +
		"d3\tprevious\tkept to roll back to\n" +
		"d4\tcurrent\tthe root's current link names it\n"
	if w.out.String() != want {
		t.Errorf("stdout %q, want %q", w.out.String(), want)
	}
}

// --apply removes, and says each kit it removed after the verdicts; --root names another root.
func TestKitPruneApplyNamesWhatItRemoved(t *testing.T) {
	plan := prunePlan
	plan.Removed = []string{"d1"}
	got := fakePruning(t, plan, nil)
	var w world
	if code := w.run(digest, "kit", "prune", "--apply", "--root", "/other/kit"); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, w.err.String())
	}
	if got.calls != 1 || !got.apply || got.root != "/other/kit" {
		t.Fatalf("asked %+v", got)
	}
	if !strings.HasSuffix(w.out.String(), "removed\td1\n") {
		t.Errorf("stdout %q does not end with the removal", w.out.String())
	}
}

// A pruning that failed is a failure of the verb: nothing on stdout claims a removal, the error is
// on stderr, and the exit is not OK.
func TestKitPruneFailureIsAFailure(t *testing.T) {
	plan := kit.Plan{Root: "/r"}
	fakePruning(t, plan, errors.New("the scan could not read a process"))
	var w world
	if code := w.run(digest, "kit", "prune", "--apply"); code == term.ExitOK {
		t.Fatal("a failed prune exited OK")
	}
	if !strings.Contains(w.err.String(), "could not read a process") {
		t.Errorf("stderr %q", w.err.String())
	}
	if strings.Contains(w.out.String(), "removed") {
		t.Errorf("stdout %q claims a removal", w.out.String())
	}
}

// A root that is not clean (a trailing slash, a doubled separator) is refused as a usage error
// before anything is looked at, so a kit's path never spells differently from the processes'.
func TestKitPruneRefusesAnUncleanRoot(t *testing.T) {
	got := fakePruning(t, prunePlan, nil)
	for _, root := range []string{"/other//kit", "/other/kit/", "/other/../kit"} {
		var w world
		if code := w.run(digest, "kit", "prune", "--root", root); code == term.ExitOK {
			t.Fatalf("the root %q was accepted", root)
		}
	}
	if got.calls != 0 {
		t.Fatal("the pruning ran for a refused root")
	}
}

// The verb is for the host's root only: a root that is not an absolute clean directory is refused
// as a usage error before anything is looked at.
func TestKitPruneRefusesARelativeRoot(t *testing.T) {
	got := fakePruning(t, prunePlan, nil)
	var w world
	if code := w.run(digest, "kit", "prune", "--root", "kit/root"); code == term.ExitOK {
		t.Fatal("a relative root was accepted")
	}
	if got.calls != 0 {
		t.Fatal("the pruning ran for a refused root")
	}
}

// fakeOtherNamespaces replaces the count of processes in other mount namespaces.
func fakeOtherNamespaces(t *testing.T, n int, fail error) {
	t.Helper()
	was := countOtherNamespaces
	t.Cleanup(func() { countOtherNamespaces = was })
	countOtherNamespaces = func() (int, error) { return n, fail }
}

// The processes in other mount namespaces are counted and said on stderr on a dry run and on an
// apply alike; the exit status and stdout are unchanged by it, and with none nothing is said.
func TestKitPruneSaysHowManyProcessesWereNotJudged(t *testing.T) {
	for _, args := range [][]string{{"kit", "prune"}, {"kit", "prune", "--apply"}} {
		fakePruning(t, prunePlan, nil)
		fakeOtherNamespaces(t, 3, nil)
		var w world
		if code := w.run(digest, args...); code != term.ExitOK {
			t.Fatalf("%v: exit %d: %s", args, code, w.err.String())
		}
		if want := "3 process(es) in other mount namespaces were not judged\n"; !strings.Contains(w.err.String(), want) {
			t.Errorf("%v: stderr %q lacks %q", args, w.err.String(), want)
		}
		if strings.Contains(w.out.String(), "not judged") {
			t.Errorf("%v: stdout %q carries the diagnostic", args, w.out.String())
		}
	}
	fakePruning(t, prunePlan, nil)
	fakeOtherNamespaces(t, 0, nil)
	var w world
	if code := w.run(digest, "kit", "prune"); code != term.ExitOK || strings.Contains(w.err.String(), "not judged") {
		t.Errorf("none other: exit %d, stderr %q", code, w.err.String())
	}
}

// The count is made, and its warning said, before anything is pruned; a count that fails stops the
// verb before the prune runs.
func TestKitPruneCountsBeforePruning(t *testing.T) {
	var order []string
	fakePruning(t, prunePlan, nil)
	prune := pruneKits
	pruneKits = func(root string, apply bool) (kit.Plan, error) {
		order = append(order, "prune")
		return prune(root, apply)
	}
	countOtherNamespaces = func() (int, error) {
		order = append(order, "count")
		return 0, nil
	}
	var w world
	if code := w.run(digest, "kit", "prune", "--apply"); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, w.err.String())
	}
	if strings.Join(order, ",") != "count,prune" {
		t.Fatalf("order %v, want count then prune", order)
	}

	got := fakePruning(t, prunePlan, nil)
	fakeOtherNamespaces(t, 0, errors.New("no ns link"))
	var w2 world
	if code := w2.run(digest, "kit", "prune", "--apply"); code == term.ExitOK {
		t.Fatal("exited OK")
	}
	if got.calls != 0 {
		t.Fatal("the prune ran after the count failed")
	}
}

// A count that could not be made is a failure, never a pass.
func TestKitPruneFailsWhenTheNamespacesCannotBeCounted(t *testing.T) {
	fakePruning(t, prunePlan, nil)
	fakeOtherNamespaces(t, 0, errors.New("no ns link"))
	var w world
	if code := w.run(digest, "kit", "prune"); code == term.ExitOK {
		t.Fatal("exited OK")
	}
	if !strings.Contains(w.err.String(), "no ns link") {
		t.Errorf("stderr %q", w.err.String())
	}
}
