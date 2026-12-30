package failures

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/homefs"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
)

// A record dated ahead of the clock is kept, never dropped: a clock that stepped back (a time
// sync, a resume) makes honest records read as future, and dropping them would hide failures a
// consumer has not read. Its time is read as now, so a consumer's high-water mark never passes
// now; the ones beyond two minutes are marked for the reader to name.
func TestLoadKeepsARecordAheadOfTheClockReadAsNow(t *testing.T) {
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
	if len(dropped) != 0 {
		t.Fatalf("dropped %v, want nothing dropped for a time ahead", dropped)
	}
	if len(recs) != 2 || recs[0].Item != item(1) || recs[1].Item != item(2) {
		t.Fatalf("kept %+v, want both records in order", recs)
	}
	if recs[0].AtMS != nowMS || recs[1].AtMS != nowMS {
		t.Fatalf("times %d and %d, want both read as now %d", recs[0].AtMS, recs[1].AtMS, nowMS)
	}
	if recs[0].Clamped || !recs[1].Clamped {
		t.Fatalf("marked %v and %v, want only the one beyond two minutes", recs[0].Clamped, recs[1].Clamped)
	}
	if MaxFutureMS != 2*60*1000 {
		t.Fatalf("MaxFutureMS = %d, want two minutes", MaxFutureMS)
	}
}

// A file written under a clock an hour ahead is not the file's fault once the clock is back: the
// next record is added to it, it is not set aside, and the records it held are kept.
func TestAppendAfterTheClockSteppedBackKeepsTheFileAndTheOrder(t *testing.T) {
	state := t.TempDir()
	a := seatDir(t, state, "t1")
	hour := time.Hour.Milliseconds()
	fileText(t, a, lineOf(t, rec("t1", item(1), testSeat, nowMS+hour))+lineOf(t, rec("t1", item(2), testSeat, nowMS+hour+10)))
	root := openSeat(t, a.Dir())
	added, aside, err := Append(root, a, mustTeam(t, "t1"), nowMS, rec("t1", item(3), testSeat, nowMS))
	if err != nil || !added || aside != "" {
		t.Fatalf("added %v aside %q err %v, want the record added and the file kept", added, aside, err)
	}
	recs, dropped, err := Load(root, a, mustTeam(t, "t1"), nowMS)
	if err != nil || len(dropped) != 0 {
		t.Fatalf("load: %v dropped %v", err, dropped)
	}
	if len(recs) != 3 || recs[0].Item != item(1) || recs[1].Item != item(2) || recs[2].Item != item(3) {
		t.Fatalf("records %+v, want the three in order", recs)
	}
	for _, r := range recs {
		if r.AtMS > nowMS {
			t.Fatalf("record %s at %d is past now %d", r.Item, r.AtMS, nowMS)
		}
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

// asidesOf are the names in dir that are set-aside failures files.
func asidesOf(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		if strings.Contains(e.Name(), ".aside-") {
			out = append(out, e.Name())
		}
	}
	return out
}

// Two set-asides in one millisecond never replace one another.
func TestAppendNeverReplacesAnEarlierAsideOfTheSameMillisecond(t *testing.T) {
	state := t.TempDir()
	a := seatDir(t, state, "t1")
	root := openSeat(t, a.Dir())
	fileText(t, a, "first garbage\n")
	_, first, err := Append(root, a, mustTeam(t, "t1"), nowMS, rec("t1", item(1), testSeat, 10))
	if err != nil {
		t.Fatal(err)
	}
	fileText(t, a, "second garbage\n")
	_, second, err := Append(root, a, mustTeam(t, "t1"), nowMS, rec("t1", item(2), testSeat, 20))
	if err != nil || second == "" || second == first {
		t.Fatalf("second aside %q (first %q), err %v", second, first, err)
	}
	for name, want := range map[string]string{first: "first garbage\n", second: "second garbage\n"} {
		got, err := os.ReadFile(name)
		if err != nil || string(got) != want {
			t.Fatalf("%s holds %q, %v; want %q", name, got, err, want)
		}
	}
}

// Only the newest MaxAsides set-aside files are kept.
func TestAppendKeepsTheNewestFiveAsides(t *testing.T) {
	state := t.TempDir()
	a := seatDir(t, state, "t1")
	root := openSeat(t, a.Dir())
	for ms := int64(1); ms <= 7; ms++ {
		if err := root.Create(a.FailuresAside(ms), []byte("old\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	fileText(t, a, "garbage\n")
	if _, _, err := Append(root, a, mustTeam(t, "t1"), nowMS, rec("t1", item(1), testSeat, 10)); err != nil {
		t.Fatal(err)
	}
	got := asidesOf(t, a.Dir())
	if len(got) != MaxAsides {
		t.Fatalf("%d asides kept: %v", len(got), got)
	}
	for _, gone := range []int64{1, 2, 3} {
		if _, err := os.Stat(a.FailuresAside(gone)); err == nil {
			t.Fatalf("aside %d, an oldest, was kept", gone)
		}
	}
	if _, err := os.Stat(a.FailuresAside(nowMS)); err != nil {
		t.Fatalf("the new aside was removed: %v", err)
	}
}

// A file that cannot be set aside is a named skip: no record is written, the file is untouched,
// and the caller is told by a *SkippedError, never a failure of its own work.
func TestAppendSkipsWhenTheFileCannotBeSetAside(t *testing.T) {
	state := t.TempDir()
	a := seatDir(t, state, "t1")
	root := openSeat(t, a.Dir())
	if err := root.Create(a.FailuresAside(nowMS), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	for n := 1; n <= asideTries; n++ {
		if err := root.Create(a.FailuresAside(nowMS)+"-"+strconv.Itoa(n), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	fileText(t, a, "garbage\n")
	added, aside, err := Append(root, a, mustTeam(t, "t1"), nowMS, rec("t1", item(1), testSeat, 10))
	var skip *SkippedError
	if !errors.As(err, &skip) || added || aside != "" {
		t.Fatalf("added %v, aside %q, err %v; want a skip", added, aside, err)
	}
	if got, err := os.ReadFile(a.Failures()); err != nil || string(got) != "garbage\n" {
		t.Fatalf("the file was touched: %q, %v", got, err)
	}
}

// A read error that is no fault of the file's content or ownership (an I/O error, no descriptor)
// skips the record and leaves the file in place, so what a consumer has deduped against survives.
func TestAppendSkipsAndKeepsTheFileWhenTheReadFailsForNoFaultOfItsOwn(t *testing.T) {
	state := t.TempDir()
	a := seatDir(t, state, "t1")
	root := openSeat(t, a.Dir())
	fileText(t, a, "whatever\n")
	load := func(*homefs.Root, paths.Seat, paths.TeamID, int64) ([]Record, []string, error) {
		return nil, nil, errors.New("input/output error")
	}
	added, aside, err := appendWith(load, root, a, mustTeam(t, "t1"), nowMS, rec("t1", item(1), testSeat, 10))
	var skip *SkippedError
	if added || aside != "" || !errors.As(err, &skip) {
		t.Fatalf("added %v, aside %q, err %v; want a skip", added, aside, err)
	}
	if got, err := os.ReadFile(a.Failures()); err != nil || string(got) != "whatever\n" {
		t.Fatalf("the file was touched: %q, %v", got, err)
	}
	if n := len(asidesOf(t, a.Dir())); n != 0 {
		t.Fatalf("%d asides made", n)
	}
}

// A read refused for ownership or type (homefs.ErrConfig) is the file's fault: it is set aside.
func TestAppendSetsAsideAFileTheReaderRefuses(t *testing.T) {
	state := t.TempDir()
	a := seatDir(t, state, "t1")
	root := openSeat(t, a.Dir())
	fileText(t, a, "whatever\n")
	load := func(*homefs.Root, paths.Seat, paths.TeamID, int64) ([]Record, []string, error) {
		return nil, nil, fmt.Errorf("%w: not this user's", homefs.ErrConfig)
	}
	added, aside, err := appendWith(load, root, a, mustTeam(t, "t1"), nowMS, rec("t1", item(1), testSeat, 10))
	if err != nil || !added || aside != a.FailuresAside(nowMS) {
		t.Fatalf("added %v, aside %q, err %v", added, aside, err)
	}
}

// A failure to write the record is a skip too: the store goes on.
func TestAppendSkipsWhenTheRecordCannotBeWritten(t *testing.T) {
	state := t.TempDir()
	a := seatDir(t, state, "t1")
	root := openSeat(t, a.Dir())
	// A directory where the temp file goes makes the replace fail.
	if err := os.Mkdir(a.Dir()+"/.failures.jsonl.new", 0o700); err != nil {
		t.Fatal(err)
	}
	added, _, err := Append(root, a, mustTeam(t, "t1"), nowMS, rec("t1", item(1), testSeat, 10))
	var skip *SkippedError
	if added || !errors.As(err, &skip) {
		t.Fatalf("added %v, err %v; want a skip", added, err)
	}
}

// A planted aside with a huge time counts as the newest: the older real ones go first, and the aside
// just made is never removed, even when it is itself the oldest, so the bound may be passed by one.
func TestPruneNeverRemovesTheAsideJustMadeWhateverIsPlanted(t *testing.T) {
	state := t.TempDir()
	a := seatDir(t, state, "t1")
	root := openSeat(t, a.Dir())
	for ms := int64(1); ms <= 3; ms++ {
		if err := root.Create(a.FailuresAside(ms), []byte("old\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	huge := make([]string, 0, MaxAsides)
	for i := range int64(MaxAsides) {
		huge = append(huge, a.FailuresAside(9_000_000_000_000_000+i))
		if err := root.Create(huge[i], []byte("planted\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	fileText(t, a, "garbage\n")
	_, aside, err := Append(root, a, mustTeam(t, "t1"), nowMS, rec("t1", item(1), testSeat, 10))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(aside); err != nil {
		t.Fatalf("the aside just made was removed: %v", err)
	}
	for _, h := range huge {
		if _, err := os.Stat(h); err != nil {
			t.Fatalf("a planted newest aside was removed: %v", err)
		}
	}
	for ms := int64(1); ms <= 3; ms++ {
		if _, err := os.Stat(a.FailuresAside(ms)); err == nil {
			t.Fatalf("old aside %d was kept", ms)
		}
	}
}

// A name that does not parse as an aside is no aside: it is never counted or deleted.
func TestPruneLeavesAnUnparsableAsideName(t *testing.T) {
	state := t.TempDir()
	a := seatDir(t, state, "t1")
	root := openSeat(t, a.Dir())
	odd := a.Failures() + ".aside-x"
	if err := root.Create(odd, []byte("keep\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for ms := int64(1); ms <= int64(MaxAsides)+2; ms++ {
		if err := root.Create(a.FailuresAside(ms), []byte("old\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	fileText(t, a, "garbage\n")
	if _, _, err := Append(root, a, mustTeam(t, "t1"), nowMS, rec("t1", item(1), testSeat, 10)); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(odd); err != nil || string(got) != "keep\n" {
		t.Fatalf("the unparsable name was touched: %q, %v", got, err)
	}
}

// A directory with an aside name cannot be unlinked: the record is written, and the failure is a
// skip, never an error of the store.
func TestPruneThatCannotRemoveAnAsideIsASkipAfterTheRecordIsWritten(t *testing.T) {
	state := t.TempDir()
	a := seatDir(t, state, "t1")
	root := openSeat(t, a.Dir())
	if err := os.Mkdir(a.FailuresAside(1), 0o700); err != nil {
		t.Fatal(err)
	}
	for ms := int64(2); ms <= int64(MaxAsides)+1; ms++ {
		if err := root.Create(a.FailuresAside(ms), []byte("old\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	fileText(t, a, "garbage\n")
	added, aside, err := Append(root, a, mustTeam(t, "t1"), nowMS, rec("t1", item(1), testSeat, 10))
	var skip *SkippedError
	if !errors.As(err, &skip) || !added || aside == "" {
		t.Fatalf("added %v, aside %q, err %v; want a skip after the write", added, aside, err)
	}
	got := Collect(statesOf(state), query())
	if len(got.Records) != 1 {
		t.Fatalf("the record was not written: %+v", got)
	}
}
