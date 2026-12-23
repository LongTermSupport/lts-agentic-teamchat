package kit

import (
	"slices"
	"testing"
	"time"
)

func at(day int) time.Time { return time.Date(2026, 12, day, 0, 0, 0, 0, time.UTC) }

func verdictOf(t *testing.T, got []Verdict, name string) Verdict {
	t.Helper()
	for _, v := range got {
		if v.Kit == name {
			return v
		}
	}
	t.Fatalf("no verdict for %s in %+v", name, got)
	return Verdict{}
}

// A kit is removable only when it is none of: current, the one step back, or named by a running
// process. Every kept kit says why.
func TestJudgeKits(t *testing.T) {
	kits := []Entry{{"d1", at(1)}, {"d2", at(2)}, {"d3", at(3)}, {"d4", at(4)}, {"d5", at(5)}}
	uses := []Use{{PID: 41, Kit: "d2"}, {PID: 42, Kit: "d2"}, {PID: 7, Kit: "d9"}}
	got, err := Judge(kits, "d5", uses)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]Keep{"d1": Removable, "d2": InUse, "d3": Removable, "d4": Previous, "d5": Current}
	for name, keep := range want {
		if v := verdictOf(t, got, name); v.Keep != keep {
			t.Errorf("%s: %v (%s), want %v", name, v.Keep, v.Why, keep)
		}
	}
	if v := verdictOf(t, got, "d2"); !slices.Equal(v.PIDs, []int{41, 42}) {
		t.Errorf("d2 pids %v", v.PIDs)
	}
	for _, v := range got {
		if v.Keep != Removable && v.Why == "" {
			t.Errorf("%s is kept and says nothing why", v.Kit)
		}
	}
	if len(got) != len(kits) {
		t.Errorf("%d verdicts for %d kits (a process naming a kit not in the root must not add one)", len(got), len(kits))
	}
}

// The kit a running process names outranks being the one step back: it says in use, with its pids.
func TestJudgeKitsInUseOutranksPrevious(t *testing.T) {
	got, err := Judge([]Entry{{"a", at(1)}, {"b", at(2)}}, "b", []Use{{PID: 9, Kit: "a"}})
	if err != nil {
		t.Fatal(err)
	}
	if v := verdictOf(t, got, "a"); v.Keep != InUse || !slices.Equal(v.PIDs, []int{9}) {
		t.Errorf("a: %+v", v)
	}
}

func TestJudgeKitsOnlyCurrentRemovesNothing(t *testing.T) {
	got, err := Judge([]Entry{{"only", at(1)}}, "only", nil)
	if err != nil {
		t.Fatal(err)
	}
	if v := verdictOf(t, got, "only"); v.Keep != Current {
		t.Errorf("%+v", v)
	}
}

// A verdict that could not be reached is an error and names nothing removable: a current link that
// names no kit of the root, or a root with no current at all.
func TestJudgeKitsRefusesWhatItCannotJudge(t *testing.T) {
	kits := []Entry{{"d1", at(1)}, {"d2", at(2)}}
	for name, current := range map[string]string{"current names no kit": "gone", "no current": ""} {
		got, err := Judge(kits, current, nil)
		if err == nil {
			t.Errorf("%s: judged %+v", name, got)
		}
		if len(got) != 0 {
			t.Errorf("%s: an error came with verdicts %+v", name, got)
		}
	}
}

// Two kits with the same modification time: the one step back is the same on every run.
func TestJudgeKitsPreviousIsDeterministic(t *testing.T) {
	kits := []Entry{{"b", at(2)}, {"a", at(2)}, {"c", at(3)}}
	for range 5 {
		got, err := Judge(slices.Clone(kits), "c", nil)
		if err != nil {
			t.Fatal(err)
		}
		if verdictOf(t, got, "b").Keep != Previous || verdictOf(t, got, "a").Keep != Removable {
			t.Fatalf("%+v", got)
		}
	}
}
