package failures

import (
	"os"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/homefs"
)

// The host and a member share one clock, so a record is trusted only a little ahead of now: a
// record two hours ahead is dropped and named, one a minute ahead is kept.
func TestLoadDropsARecordAheadOfTheClockByMoreThanTwoMinutes(t *testing.T) {
	state := t.TempDir()
	a := seatDir(t, state, "t1")
	near := rec("t1", item(1), testSeat, nowMS+60_000)
	far := rec("t1", item(2), testSeat, nowMS+2*60*60*1000)
	fileText(t, a, lineOf(t, near)+lineOf(t, far))
	root, err := homefs.Open(a.Dir(), homefs.Private)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := root.Close(); err != nil {
			t.Error(err)
		}
	}()
	recs, dropped, err := Load(root, a, mustTeam(t, "t1"), nowMS)
	if err != nil {
		t.Fatal(err)
	}
	if len(recs) != 1 || recs[0].Item != item(1) {
		t.Fatalf("kept %+v, want the record a minute ahead only", recs)
	}
	if len(dropped) != 1 || !strings.Contains(dropped[0], "line 2 dropped") {
		t.Fatalf("dropped %v, want line 2 named", dropped)
	}
	if MaxFutureMS != 2*60*1000 {
		t.Fatalf("MaxFutureMS = %d, want two minutes", MaxFutureMS)
	}
}

func openSeat(t *testing.T, dir string) *homefs.Root {
	t.Helper()
	root, err := homefs.Open(dir, homefs.Private)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := root.Close(); err != nil {
			t.Error(err)
		}
	})
	return root
}

// The record is an add-on and never stops the store: a file of the member's own that does not
// read cleanly is moved aside, whole and named, and a fresh file takes the new record.
func TestAppendSetsACorruptFileAsideAndWritesTheRecord(t *testing.T) {
	state := t.TempDir()
	a := seatDir(t, state, "t1")
	fileText(t, a, lineOf(t, rec("t1", item(1), testSeat, 10))+"garbage\n")
	root := openSeat(t, a.Dir())
	added, aside, err := Append(root, a, mustTeam(t, "t1"), nowMS, rec("t1", item(2), testSeat, 20))
	if err != nil || !added {
		t.Fatalf("added %v, err %v", added, err)
	}
	if want := a.FailuresAside(nowMS); aside != want {
		t.Fatalf("aside %q, want %q", aside, want)
	}
	kept, err := os.ReadFile(aside)
	if err != nil || !strings.Contains(string(kept), "garbage") {
		t.Fatalf("the corrupt file was not kept whole: %q, %v", kept, err)
	}
	got := Collect(statesOf(state), query())
	if len(got.Problems) != 0 || len(got.Records) != 1 || got.Records[0].Item != item(2) {
		t.Fatalf("a leftover aside file is no problem and the fresh file is clean: %+v", got)
	}
	if _, aside, err = Append(root, a, mustTeam(t, "t1"), nowMS, rec("t1", item(3), testSeat, 30)); err != nil || aside != "" {
		t.Fatalf("a clean file was set aside again: %q, %v", aside, err)
	}
}

// A file over the cap, or one that is not a regular file, is set aside as well.
func TestAppendSetsAnOversizeFileAside(t *testing.T) {
	state := t.TempDir()
	a := seatDir(t, state, "t1")
	fileText(t, a, strings.Repeat("x", MaxFile+1))
	root := openSeat(t, a.Dir())
	added, aside, err := Append(root, a, mustTeam(t, "t1"), nowMS, rec("t1", item(1), testSeat, 10))
	if err != nil || !added || aside == "" {
		t.Fatalf("added %v, aside %q, err %v", added, aside, err)
	}
}
