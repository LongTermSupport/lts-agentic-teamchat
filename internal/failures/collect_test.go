package failures

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/homefs"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
)

// checkoutDir is a pool checkout directory name: 32 lowercase hex digits, built so no
// literal of that shape sits in the source for a secret scanner to take as a key.
var checkoutDir = strings.Repeat("ab", 16)

// mkdir makes dir, every new directory mode 0700 as a member's state is.
func mkdir(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
}

// seatDir makes the seat directory dir/<team>.
func seatDir(t *testing.T, dir, team string) paths.Seat {
	t.Helper()
	mkdir(t, filepath.Join(dir, team))
	seat, err := paths.StateSeat(dir, mustTeam(t, team))
	if err != nil {
		t.Fatal(err)
	}
	return seat
}

// writeFailures records rs in seat's failures file through the writer, as a member does.
func writeFailures(t *testing.T, seat paths.Seat, team string, rs ...Record) {
	t.Helper()
	root, err := homefs.Open(seat.Dir(), homefs.Private)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := root.Close(); err != nil {
			t.Error(err)
		}
	}()
	if _, _, err := Append(root, seat, mustTeam(t, team), nowMS, rs...); err != nil {
		t.Fatal(err)
	}
}

func fileText(t *testing.T, seat paths.Seat, text string) {
	t.Helper()
	if err := os.WriteFile(seat.Failures(), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func lineOf(t *testing.T, r Record) string {
	t.Helper()
	var b strings.Builder
	if err := Encode(&b, []Record{r}); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func query() Query { return Query{NowMS: nowMS} }

func statesOf(dir string) Source { return Source{States: []Root{{Path: dir}}} }

func TestCollectMergesEveryStateOfARoot(t *testing.T) {
	state := t.TempDir()
	writeFailures(t, seatDir(t, state, "t1"), "t1", rec("t1", item(1), testSeat, 20), rec("t1", item(2), testSeat, 40))
	writeFailures(t, seatDir(t, state, "t2"), "t2", rec("t2", item(3), testSeat2, 30))
	got := Collect(statesOf(state), query())
	if len(got.Problems) != 0 || got.Reached != 2 || len(got.Records) != 3 {
		t.Fatalf("%+v", got)
	}
	if got.Records[0].AtMS != 20 || got.Records[1].AtMS != 30 || got.Records[2].AtMS != 40 {
		t.Fatalf("not oldest first: %+v", got.Records)
	}
	q := query()
	q.SinceMS = 20
	if got := Collect(statesOf(state), q); len(got.Records) != 2 {
		t.Fatalf("since 20: %+v", got.Records)
	}
	q = query()
	q.Team = "t2"
	if got := Collect(statesOf(state), q); len(got.Records) != 1 || got.Reached != 1 {
		t.Fatalf("team t2: %+v", got)
	}
}

func TestCollectWalksTheSeatStoreByGrammarAndNeverReleased(t *testing.T) {
	home := t.TempDir()
	root := filepath.Join(home, "teamchat", "seats")
	writeFailures(t, seatDir(t, filepath.Join(root, "sessions", "s1"), "t1"), "t1", rec("t1", item(1), testSeat, 10))
	mkdir(t, filepath.Join(root, "pool", checkoutDir, "t1", "seatone"))
	// A released seat is never read, and a claim in progress is no seat.
	writeFailures(t, seatDir(t, filepath.Join(root, "released", "sessions", "s1"), "t1"), "t1", rec("t1", item(9), testSeat, 99))
	mkdir(t, filepath.Join(root, "sessions", "s1", "t1.new-0123456789abcdef"))
	mkdir(t, filepath.Join(root, "sessions", "s1", "t1.aside-1"))
	got := Collect(Source{SeatStores: []Root{{Path: home}}}, query())
	if len(got.Records) != 1 || got.Records[0].AtMS != 10 {
		t.Fatalf("records %+v", got.Records)
	}
	if got.Reached != 2 || len(got.Problems) != 0 {
		t.Fatalf("reached %d with problems %v, want the session seat and the pool seat", got.Reached, got.Problems)
	}
}

func TestCollectNamesADirectoryThatDoesNotParse(t *testing.T) {
	state := t.TempDir()
	writeFailures(t, seatDir(t, state, "t1"), "t1", rec("t1", item(1), testSeat, 10))
	mkdir(t, filepath.Join(state, "Not A Team"))
	got := Collect(statesOf(state), query())
	if len(got.Records) != 1 || len(got.Problems) != 1 || !strings.Contains(got.Problems[0], "Not A Team") {
		t.Fatalf("%+v", got)
	}
}

func TestCollectNamesAnUnreadableStoreAndStillReturnsTheRest(t *testing.T) {
	state := t.TempDir()
	a := seatDir(t, state, "t1")
	b := seatDir(t, state, "t2")
	writeFailures(t, a, "t1", rec("t1", item(1), testSeat, 10))
	writeFailures(t, b, "t2", rec("t2", item(2), testSeat, 20))
	if err := os.Chmod(b.Dir(), 0o755); err != nil {
		t.Fatal(err)
	}
	got := Collect(statesOf(state), query())
	if len(got.Records) != 1 || len(got.Problems) != 1 || !strings.Contains(got.Problems[0], b.Dir()) {
		t.Fatalf("%+v", got)
	}
	if got.Reached != 1 {
		t.Fatalf("reached %d, want only the readable store", got.Reached)
	}
}

func TestCollectRootThatIsAbsent(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "none")
	got := Collect(Source{States: []Root{{Path: missing, Optional: true}}}, query())
	if len(got.Problems) != 1 || got.Reached != 0 || !strings.Contains(got.Problems[0], ReachedNone) {
		t.Fatalf("an optional root that is absent leaves no store reached, which is a problem: %+v", got)
	}
	got = Collect(statesOf(missing), query())
	if len(got.Problems) != 1 || !strings.Contains(got.Problems[0], missing) {
		t.Fatalf("a named root that is absent is the one problem, and already says why nothing was reached: %+v", got)
	}
}

// Records dated beyond two minutes ahead are read as now and counted in a note, never a problem:
// the data is whole, only its times were bounded, so the result is not partial.
func TestCollectNamesTheRecordsItReadAsNow(t *testing.T) {
	root := t.TempDir()
	hour := time.Hour.Milliseconds()
	writeFailures(t, seatDir(t, root, "t1"), "t1", rec("t1", item(1), testSeat, nowMS+hour), rec("t1", item(2), testSeat, nowMS+hour+1))
	writeFailures(t, seatDir(t, root, "t2"), "t2", rec("t2", item(3), testSeat, nowMS-5))
	got := Collect(statesOf(root), query())
	if len(got.Problems) != 0 || len(got.Records) != 3 {
		t.Fatalf("a time ahead is no problem: %+v", got)
	}
	for _, r := range got.Records {
		if r.AtMS > nowMS {
			t.Fatalf("record %s at %d is past now %d", r.Item, r.AtMS, nowMS)
		}
	}
	if len(got.Notes) != 1 || !strings.Contains(got.Notes[0], "2 records") || !strings.Contains(got.Notes[0], "as now") {
		t.Fatalf("notes %v, want one naming the 2 records read as now", got.Notes)
	}
	if clean := Collect(statesOf(root), Query{NowMS: nowMS + 2*hour}); len(clean.Notes) != 0 {
		t.Fatalf("a clock past the records needs no note: %v", clean.Notes)
	}
}

// A host where no member store was reached cannot say there are no failures: the result names
// that as a problem, so a caller reading only the exit code cannot take it for a clean none.
func TestCollectNoStoreReachedIsAProblemNotANone(t *testing.T) {
	empty := t.TempDir()
	got := Collect(statesOf(empty), query())
	if got.Reached != 0 || len(got.Records) != 0 || len(got.Problems) != 1 || !strings.Contains(got.Problems[0], ReachedNone) {
		t.Fatalf("an existing root holding no member store: %+v", got)
	}
	root := t.TempDir()
	writeFailures(t, seatDir(t, root, "t1"), "t1", rec("t1", item(1), testSeat, 20))
	if got := Collect(statesOf(root), query()); got.Reached == 0 || len(got.Problems) != 0 {
		t.Fatalf("a reached store is no problem: %+v", got)
	}
}

// A seat directory that holds no failures file is a healthy host's normal state, the member never
// having failed a delivery: the store is reached, holds nothing, and is no problem.
func TestCollectASeatDirectoryWithNoFailuresFileIsReachedAndHoldsNothing(t *testing.T) {
	root := t.TempDir()
	seatDir(t, root, "t1")
	got := Collect(statesOf(root), query())
	if got.Reached != 1 || len(got.Records) != 0 || len(got.Problems) != 0 {
		t.Fatalf("a seat directory with no failures file: %+v, want reached 1, no records, no problem", got)
	}
}

func TestCollectAHostileFileIsDroppedAndNamedNeverTrusted(t *testing.T) {
	state := t.TempDir()
	a := seatDir(t, state, "t1")
	good := rec("t1", item(1), testSeat, 10)
	foreign := rec("t2", item(2), testSeat, 11)
	unknown := Record{V: Version, Team: "t1", Seat: testSeat, Reason: "weird", AtMS: 12, Item: item(3)}
	fileText(t, a, lineOf(t, good)+lineOf(t, foreign)+lineOf(t, unknown)+"not json\n")
	got := Collect(statesOf(state), query())
	if len(got.Records) != 1 || got.Records[0].Item != item(1) {
		t.Fatalf("records %+v", got.Records)
	}
	if len(got.Problems) != 3 {
		t.Fatalf("problems %v, want the three bad lines named", got.Problems)
	}
}

func TestCollectAHalfWrittenFileKeepsWhatIsWhole(t *testing.T) {
	state := t.TempDir()
	a := seatDir(t, state, "t1")
	whole := lineOf(t, rec("t1", item(1), testSeat, 10))
	half := lineOf(t, rec("t1", item(2), testSeat, 11))
	fileText(t, a, whole+half[:len(half)/2])
	got := Collect(statesOf(state), query())
	if len(got.Records) != 1 || len(got.Problems) != 1 {
		t.Fatalf("%+v", got)
	}
}

func TestCollectAFiveMegabyteLineIsAnUnreadableStore(t *testing.T) {
	state := t.TempDir()
	a := seatDir(t, state, "t1")
	fileText(t, a, strings.Repeat("x", 5<<20)+"\n")
	got := Collect(statesOf(state), query())
	if len(got.Records) != 0 || len(got.Problems) != 1 || !strings.Contains(got.Problems[0], a.Failures()) {
		t.Fatalf("%+v", got)
	}
}

func TestCollectKeepsTheNewest256OfAStore(t *testing.T) {
	state := t.TempDir()
	a := seatDir(t, state, "t1")
	var b strings.Builder
	for i := range 300 {
		b.WriteString(lineOf(t, rec("t1", fmt.Sprintf("$%s%03d", strings.Repeat("a", 40), i), testSeat, int64(1000+i))))
	}
	fileText(t, a, b.String())
	got := Collect(statesOf(state), query())
	if len(got.Records) != MaxRecords || got.Records[0].AtMS != 1044 {
		t.Fatalf("kept %d, first %d", len(got.Records), got.Records[0].AtMS)
	}
}

func TestCollectManyBadLinesAreNamedWithinABound(t *testing.T) {
	state := t.TempDir()
	a := seatDir(t, state, "t1")
	fileText(t, a, strings.Repeat("x\n", 10_000))
	got := Collect(statesOf(state), query())
	if len(got.Records) != 0 || len(got.Problems) == 0 || len(got.Problems) > MaxNamed+1 {
		t.Fatalf("%d problems", len(got.Problems))
	}
}

func TestCollectMembersByIdentityAndAnUnmatchedSeatIsAProblem(t *testing.T) {
	state := t.TempDir()
	writeFailures(t, seatDir(t, state, "t1"), "t1", rec("t1", item(1), testSeat, 10))
	writeFailures(t, seatDir(t, state, "t2"), "t2", rec("t2", item(2), testSeat, 20))
	ident := func(_ *homefs.Root, s paths.Seat) (string, error) {
		if filepath.Base(s.Dir()) == "t1" {
			return "r.1+s.podman", nil
		}
		return "r.2+s.podman", nil
	}
	q := query()
	q.Members, q.Identify = []string{"r.2+s.podman"}, ident
	got := Collect(statesOf(state), q)
	if len(got.Records) != 1 || got.Records[0].Team != "t2" || len(got.Problems) != 0 {
		t.Fatalf("%+v", got)
	}
	q.Members = []string{"r.9+s.podman"}
	got = Collect(statesOf(state), q)
	if len(got.Problems) != 1 || !strings.Contains(got.Problems[0], "r.9+s.podman") {
		t.Fatalf("%+v", got)
	}
}

func TestAppendOnceAndNoTempLeftBehind(t *testing.T) {
	state := t.TempDir()
	a := seatDir(t, state, "t1")
	writeFailures(t, a, "t1", rec("t1", item(1), testSeat, 10))
	writeFailures(t, a, "t1", rec("t1", item(1), testSeat, 50))
	entries, err := os.ReadDir(a.Dir())
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("directory holds %v", entries)
	}
	got := Collect(statesOf(state), query())
	if len(got.Records) != 1 || got.Records[0].AtMS != 10 {
		t.Fatalf("%+v", got.Records)
	}
}
