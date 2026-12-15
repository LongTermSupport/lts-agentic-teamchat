package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/failures"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/exits"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/homefs"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
)

const failSeat = "myrepo.2+desk.podman"

// failItemN is a valid event ID that differs by n.
func failItemN(n int) string { return "$" + strings.Repeat(string(rune('a'+n%26)), 43) }

type failWorld struct {
	t      *testing.T
	home   string
	state  string // a seat state root of team directories
	out    bytes.Buffer
	stderr bytes.Buffer
}

func newFailWorld(t *testing.T) *failWorld {
	t.Helper()
	home := t.TempDir()
	w := &failWorld{t: t, home: home, state: filepath.Join(home, ".config", "teamchat", "seats")}
	if err := os.MkdirAll(w.state, 0o700); err != nil {
		t.Fatal(err)
	}
	return w
}

func (w *failWorld) env(args ...string) Env {
	w.out.Reset()
	w.stderr.Reset()
	get := func(k string) string {
		switch k {
		case "HOME":
			return w.home
		case "XDG_RUNTIME_DIR":
			return filepath.Join(w.home, "run")
		}
		return ""
	}
	return Env{Args: append([]string{"failures"}, args...), Stdout: &w.out, Stderr: &w.stderr, Getenv: get}
}

func (w *failWorld) run(args ...string) int {
	w.t.Helper()
	return int(Run(w.env(args...)))
}

// record writes one failure for team into its seat directory under dir through the failures
// package, as a member does.
func (w *failWorld) record(dir, team, item string, at int64) {
	w.t.Helper()
	id, err := paths.ParseTeamID(team)
	if err != nil {
		w.t.Fatal(err)
	}
	seatDir := filepath.Join(dir, team)
	if err := os.MkdirAll(seatDir, 0o700); err != nil {
		w.t.Fatal(err)
	}
	seat, err := paths.SeatAt(seatDir)
	if err != nil {
		w.t.Fatal(err)
	}
	root, err := homefs.Open(seatDir, homefs.Private)
	if err != nil {
		w.t.Fatal(err)
	}
	_, _, appendErr := failures.Append(root, seat, id, 1_800_000_000_000,
		failures.Record{V: failures.Version, Team: team, Seat: failSeat, Reason: failures.ReasonBounced, AtMS: at, Item: item})
	if err := root.Close(); err != nil {
		w.t.Fatal(err)
	}
	if appendErr != nil {
		w.t.Fatal(appendErr)
	}
}

func (w *failWorld) lines() []map[string]any {
	w.t.Helper()
	var out []map[string]any
	for _, l := range strings.Split(strings.TrimSuffix(w.out.String(), "\n"), "\n") {
		if l == "" {
			continue
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(l), &m); err != nil {
			w.t.Fatalf("stdout line %q: %v", l, err)
		}
		out = append(out, m)
	}
	return out
}

// The verb prints the host's records as JSON lines, oldest first, only those newer than --since,
// and says on stderr how many stores it reached; stdout carries nothing else.
func TestFailuresPrintsRecordsOldestFirstFromAPlainHostProcess(t *testing.T) {
	w := newFailWorld(t)
	w.record(w.state, "t1", failItemN(1), 20)
	w.record(w.state, "t2", failItemN(2), 10)
	w.record(w.state, "t1", failItemN(3), 30)
	if code := w.run("--since", "0", "--all-members"); code != 0 {
		t.Fatalf("exit %d: %s", code, w.stderr.String())
	}
	got := w.lines()
	if len(got) != 3 || got[0]["at_ms"] != float64(10) || got[1]["at_ms"] != float64(20) || got[2]["at_ms"] != float64(30) {
		t.Fatalf("stdout %s", w.out.String())
	}
	for _, k := range []string{"v", "team", "seat", "reason", "at_ms", "item"} {
		if _, ok := got[0][k]; !ok {
			t.Errorf("key %s missing", k)
		}
	}
	if !strings.Contains(w.stderr.String(), "reached 2 stores") {
		t.Errorf("stderr %q does not say how many stores were reached", w.stderr.String())
	}
	if code := w.run("--since", "20", "--all-members", "--team", "t1"); code != 0 {
		t.Fatalf("exit %d: %s", code, w.stderr.String())
	}
	if got := w.lines(); len(got) != 1 || got[0]["at_ms"] != float64(30) || got[0]["team"] != "t1" {
		t.Fatalf("since 20 for t1: %s", w.out.String())
	}
}

func TestFailuresNoRecordsInAReachedStoreIsExitZeroWithNoOutput(t *testing.T) {
	w := newFailWorld(t)
	w.record(w.state, "t1", failItemN(1), 10)
	if code := w.run("--since", "20", "--all-members"); code != 0 || w.out.Len() != 0 {
		t.Fatalf("exit %d with %q: %s", code, w.out.String(), w.stderr.String())
	}
	if !strings.Contains(w.stderr.String(), "reached 1 stores") {
		t.Errorf("stderr %q does not say a store was reached", w.stderr.String())
	}
}

// A record dated far ahead (a clock that stepped back) is printed read as now and named on stderr;
// the exit stays 0, for the data is whole and only its time was bounded.
func TestFailuresReadsARecordAheadOfTheClockAsNowAndSaysSo(t *testing.T) {
	w := newFailWorld(t)
	const planted = 4_000_000_000_000 // far past any clock this suite runs under
	w.record(w.state, "t1", failItemN(1), planted)
	if code := w.run("--since", "0", "--all-members"); code != 0 {
		t.Fatalf("exit %d: %s", code, w.stderr.String())
	}
	got := w.lines()
	if len(got) != 1 {
		t.Fatalf("stdout %s, want the one record", w.out.String())
	}
	at, ok := got[0]["at_ms"].(float64)
	if !ok || at <= 0 || at >= planted {
		t.Fatalf("at_ms %v in %s, want the planted time read as now", got[0]["at_ms"], w.out.String())
	}
	if !strings.Contains(w.stderr.String(), "read as now") {
		t.Errorf("stderr %q does not name the record read as now", w.stderr.String())
	}
}

// A member that has never failed a delivery has a seat directory and no failures file: the host
// reaches it and has nothing to print, which is exit 0, never the exit 3 of reaching no store.
func TestFailuresASeatDirectoryWithNoFailuresFileIsExitZeroWithNoOutput(t *testing.T) {
	w := newFailWorld(t)
	if err := os.MkdirAll(filepath.Join(w.state, "t1"), 0o700); err != nil {
		t.Fatal(err)
	}
	if code := w.run("--since", "0", "--all-members"); code != 0 || w.out.Len() != 0 {
		t.Fatalf("exit %d with %q: %s", code, w.out.String(), w.stderr.String())
	}
	if !strings.Contains(w.stderr.String(), "reached 1 stores") {
		t.Errorf("stderr %q does not say a store was reached", w.stderr.String())
	}
}

// A host that reaches no store cannot say it has no failures: the exit is 3 and stderr names it,
// so a caller reading only the exit code never takes it for a clean none.
func TestFailuresReachingNoStoreIsExitThreeAndNamed(t *testing.T) {
	w := newFailWorld(t)
	if code := w.run("--since", "0", "--all-members"); code != 3 || w.out.Len() != 0 {
		t.Fatalf("exit %d with %q, want 3 and no output: %s", code, w.out.String(), w.stderr.String())
	}
	if !strings.Contains(w.stderr.String(), "no member store was reached") {
		t.Errorf("stderr %q does not name that no store was reached", w.stderr.String())
	}
}

func TestFailuresReadsTheOwnersSessionSeatsAndNamesStateRoots(t *testing.T) {
	w := newFailWorld(t)
	home := filepath.Join(w.home, ".local", "state")
	session := filepath.Join(home, "teamchat", "seats", "sessions", "s1")
	w.record(session, "t1", failItemN(1), 5)
	if code := w.run("--since", "0", "--all-members"); code != 0 || len(w.lines()) != 1 {
		t.Fatalf("exit %d: %s%s", code, w.out.String(), w.stderr.String())
	}
	other := t.TempDir()
	w.record(other, "t2", failItemN(2), 6)
	if code := w.run("--since", "0", "--all-members", "--state", other); code != 0 {
		t.Fatalf("exit %d: %s", code, w.stderr.String())
	}
	if got := w.lines(); len(got) != 1 || got[0]["team"] != "t2" {
		t.Fatalf("--state replaces the defaults: %s", w.out.String())
	}
}

// An unreadable store is named on stderr and the exit is 3, with the readable stores' records
// printed: output and exit 3 is partial data, never none.
func TestFailuresNamesAnUnreadableStoreAndExitsThree(t *testing.T) {
	w := newFailWorld(t)
	w.record(w.state, "t1", failItemN(1), 10)
	w.record(w.state, "t2", failItemN(2), 20)
	bad := filepath.Join(w.state, "t2")
	if err := os.Chmod(bad, 0o755); err != nil {
		t.Fatal(err)
	}
	code := w.run("--since", "0", "--all-members")
	if code != 3 {
		t.Fatalf("exit %d, want 3: %s", code, w.stderr.String())
	}
	if len(w.lines()) != 1 || !strings.Contains(w.stderr.String(), bad) {
		t.Fatalf("stdout %q stderr %q", w.out.String(), w.stderr.String())
	}
}

func TestFailuresNeedsSinceAndExactlyOneWayToNameMembers(t *testing.T) {
	w := newFailWorld(t)
	for _, args := range [][]string{
		{"--all-members"},
		{"--since", "0"},
		{"--since", "0", "--all-members", "--member", failSeat},
		{"--since", "x", "--all-members"},
		{"--since", "0", "--member", "devops"},
	} {
		if code := w.run(args...); code != int(exits.ExitUsage) || w.out.Len() != 0 {
			t.Errorf("%v: exit %d, stdout %q", args, code, w.out.String())
		}
	}
}

// A named seat with no store found is not "no failures": it is named and the exit is 3.
func TestFailuresMemberNotFoundIsExitThree(t *testing.T) {
	w := newFailWorld(t)
	w.record(w.state, "t1", failItemN(1), 10)
	identified := failuresIdentify
	t.Cleanup(func() { failuresIdentify = identified })
	failuresIdentify = func(*homefs.Root, paths.Seat) (string, error) { return "other.9+desk.podman", nil }
	code := w.run("--since", "0", "--member", failSeat)
	if code != 3 || w.out.Len() != 0 || !strings.Contains(w.stderr.String(), failSeat) {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, w.out.String(), w.stderr.String())
	}
	failuresIdentify = func(*homefs.Root, paths.Seat) (string, error) { return failSeat, nil }
	if code := w.run("--since", "0", "--member", failSeat); code != 0 || len(w.lines()) != 1 {
		t.Fatalf("exit %d: %s%s", code, w.out.String(), w.stderr.String())
	}
}

func TestFailuresIsAHostVerbWithItsHelp(t *testing.T) {
	v, ok := lookup("failures")
	if !ok || v.Agent {
		t.Fatalf("failures verb %+v, want a verb that is not an agent's", v)
	}
	text := helpVerb(v)
	for _, want := range []string{"--since", "--all-members", "--member", "--state", "exit 3", "another OS user", "LXC guest", "at_ms"} {
		if !strings.Contains(text, want) {
			t.Errorf("help does not say %q:\n%s", want, text)
		}
	}
}
