package failures

import (
	"errors"
	"os"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/homefs"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
)

// A line longer than one record may be is dropped and named for the limit it passes, and the
// whole lines before it and after it are kept.
func TestLoadDropsAnOverlongLineAndKeepsTheRest(t *testing.T) {
	a := seatDir(t, t.TempDir(), "t1")
	before := rec("t1", item(1), testSeat, 10)
	after := rec("t1", item(2), testSeat, 20)
	fileText(t, a, lineOf(t, before)+strings.Repeat("x", MaxLine+1)+"\n"+lineOf(t, after))
	root := openSeat(t, a.Dir())
	recs, dropped, err := Load(root, a, mustTeam(t, "t1"), nowMS)
	if err != nil || len(recs) != 2 || recs[0].Item != before.Item || recs[1].Item != after.Item {
		t.Fatalf("recs %+v, err %v; want the line before and the line after", recs, err)
	}
	if want := "longer than " + strconv.Itoa(MaxLine) + " bytes"; len(dropped) != 1 || !strings.Contains(dropped[0], want) {
		t.Fatalf("dropped %q, want one naming %q", dropped, want)
	}
}

// A record that is not the team's is refused before the file is read, and nothing is written.
func TestAppendRefusesARecordOfAnotherTeamAndWritesNothing(t *testing.T) {
	a := seatDir(t, t.TempDir(), "t1")
	root := openSeat(t, a.Dir())
	added, aside, err := Append(root, a, mustTeam(t, "t1"), nowMS, rec("t2", item(1), testSeat, 10))
	if err == nil || added || aside != "" || !strings.Contains(err.Error(), "refusing to write a record") {
		t.Fatalf("added %v, aside %q, err %v; want a refusal", added, aside, err)
	}
	if _, statErr := os.Stat(a.Failures()); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("a file was written: %v", statErr)
	}
}

// A query for named seats with no way to tell whose store is whose, or one that cannot be told,
// names a problem for the store and does not read it.
func TestCollectMembersWithoutAnIdentityOrWithOneThatFailsAreProblems(t *testing.T) {
	state := t.TempDir()
	writeFailures(t, seatDir(t, state, "t1"), "t1", rec("t1", item(1), testSeat, 10))
	q := query()
	q.Members = []string{"r.1+s.podman"}
	got := Collect(statesOf(state), q)
	if len(got.Records) != 0 || !strings.Contains(strings.Join(got.Problems, "\n"), "no way to tell whose store it is") {
		t.Fatalf("no identity: %+v", got)
	}
	q.Identify = func(*homefs.Root, paths.Seat) (string, error) { return "", errors.New("unreadable identity") }
	got = Collect(statesOf(state), q)
	if len(got.Records) != 0 || !strings.Contains(strings.Join(got.Problems, "\n"), "unreadable identity") {
		t.Fatalf("failing identity: %+v", got)
	}
}

// A seat store root that is absent is a problem when it is named. When it is optional it is no
// problem of its own, but a query that reached no store at all still says so; either way no
// store was reached.
func TestCollectASeatStoreRootThatIsAbsent(t *testing.T) {
	missing := t.TempDir() + "/none"
	got := Collect(Source{SeatStores: []Root{{Path: missing}}}, query())
	if len(got.Problems) != 1 || got.Reached != 0 {
		t.Fatalf("a named store root that is absent: %+v", got)
	}
	got = Collect(Source{SeatStores: []Root{{Path: missing, Optional: true}}}, query())
	if len(got.Problems) != 1 || !strings.Contains(got.Problems[0], ReachedNone) || got.Reached != 0 {
		t.Fatalf("an optional store root that is absent: %+v", got)
	}
}

// A skip names the file it concerns and the cause, and the cause stays reachable through it.
func TestSkippedErrorNamesTheFileAndKeepsTheCause(t *testing.T) {
	cause := errors.New("disk full")
	err := &SkippedError{Path: "/state/failures.jsonl", Err: cause}
	if got := err.Error(); !strings.Contains(got, "/state/failures.jsonl") || !strings.Contains(got, "disk full") {
		t.Fatalf("Error = %q, want the path and the cause", got)
	}
	if !errors.Is(err, cause) {
		t.Fatal("the cause is not reachable through the skip")
	}
}

// Path is the seat's own failures file.
func TestPathIsTheSeatsFailuresFile(t *testing.T) {
	a := seatDir(t, t.TempDir(), "t1")
	if got, want := Path(a), a.Dir()+"/failures.jsonl"; got != want {
		t.Fatalf("Path = %q, want the seat's directory and the file name %q", got, want)
	}
}

// A value quoted back from an untrusted file is bounded, and made valid text.
func TestClipBoundsAndCleansWhatIsQuotedBack(t *testing.T) {
	long := strings.Repeat("a", 100)
	if got := clip(long); got != strings.Repeat("a", 40)+"..." {
		t.Errorf("a long value clipped to %q", got)
	}
	if got := clip("ok"); got != "ok" {
		t.Errorf("a short value changed to %q", got)
	}
	if got := clip("a\xffb"); got != "a?b" {
		t.Errorf("an invalid byte became %q, want it replaced", got)
	}
}

// What is quoted back is valid text whatever the value holds and wherever the limit falls.
func TestClipGivesValidTextAtTheLimit(t *testing.T) {
	for name, c := range map[string]struct{ in, want string }{
		"exactly 40 bytes is unchanged":          {strings.Repeat("a", 40), strings.Repeat("a", 40)},
		"41 bytes is clipped":                    {strings.Repeat("a", 41), strings.Repeat("a", 40) + "..."},
		"50 invalid bytes in a row":              {strings.Repeat("\xff", 50), "?"},
		"60 bytes of invalid and valid mixed":    {strings.Repeat("\xffa", 30), strings.Repeat("?a", 20) + "..."},
		"a multibyte character across the limit": {strings.Repeat("a", 39) + "€", strings.Repeat("a", 39) + "..."},
		"a four-byte character across the limit": {strings.Repeat("a", 38) + "😀", strings.Repeat("a", 38) + "..."},
		"a multibyte character ending at it":     {strings.Repeat("a", 37) + "€" + "b", strings.Repeat("a", 37) + "€..."},
	} {
		t.Run(name, func(t *testing.T) {
			got := clip(c.in)
			if got != c.want {
				t.Errorf("clip gave %q, want %q", got, c.want)
			}
			if !utf8.ValidString(got) {
				t.Errorf("clip gave invalid text %q", got)
			}
		})
	}
}

// Records order by time, then team, then seat, then item, and are equal only when all agree.
func TestCmpRecordsOrdersByTimeThenTeamThenSeatThenItem(t *testing.T) {
	base := rec("t1", item(1), testSeat, 10)
	later := base
	later.AtMS = 20
	otherTeam := base
	otherTeam.Team = "t2"
	otherSeat := base
	otherSeat.Seat = testSeat + "z"
	otherItem := rec("t1", item(2), testSeat, 10)
	for name, c := range map[string]struct {
		a, b Record
		want int
	}{
		"earlier time first": {base, later, -1},
		"later time last":    {later, base, 1},
		"team decides":       {base, otherTeam, -1},
		"team reversed":      {otherTeam, base, 1},
		"seat decides":       {base, otherSeat, -1},
		"seat reversed":      {otherSeat, base, 1},
		"item decides":       {base, otherItem, -1},
		"item reversed":      {otherItem, base, 1},
		"all equal":          {base, base, 0},
	} {
		if got := cmpRecords(c.a, c.b); got != c.want {
			t.Errorf("%s: cmpRecords = %d, want %d", name, got, c.want)
		}
	}
}

// A set-aside name is read as its time and counter; a name that is not one is no aside.
func TestAsideKeyReadsTimeAndCounterAndRefusesTheRest(t *testing.T) {
	for name, c := range map[string]struct {
		in    string
		ms, n int64
		ok    bool
	}{
		"time only":                      {"f.aside-5", 5, 0, true},
		"time and counter":               {"f.aside-5-3", 5, 3, true},
		"no marker":                      {"f.jsonl", 0, 0, false},
		"time is not a number":           {"f.aside-x", 0, 0, false},
		"counter is not":                 {"f.aside-5-y", 0, 0, false},
		"time is empty":                  {"f.aside-", 0, 0, false},
		"time is empty before a counter": {"f.aside--5", 0, 0, false},
	} {
		ms, n, ok := asideKey(c.in)
		if ms != c.ms || n != c.n || ok != c.ok {
			t.Errorf("%s: asideKey(%q) = %d, %d, %v; want %d, %d, %v", name, c.in, ms, n, ok, c.ms, c.n, c.ok)
		}
	}
}
