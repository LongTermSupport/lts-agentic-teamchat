package seat

import (
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-teamchat/paths"

	memberstate "github.com/LongTermSupport/lts-agentic-teamchat/member/state"
)

// Issue 178: a release moves a session's seat directory whole, work.json included, and the next
// take makes a fresh one with only the token and the bundle, so the team's own work ledger started
// empty after every release. A take now carries work.json, and only work.json, from the newest
// released directory of the same session and team that has one.

const ledgerGood = `{"v":1,"next":3,"rows":[` +
	`{"id":"W1","what":"land the ledger","owner":"repo.2+desk.podman","waits_on":"CI","next_check_ms":1760000900000,"links":["https://example.com/pr/1"],"status":"waiting","opened_ms":1760000000000,"updated_ms":1760000000000},` +
	`{"id":"W2","what":"ask about the licence","owner":null,"waits_on":null,"next_check_ms":null,"links":[],"status":"open","opened_ms":1760000000000,"updated_ms":1760000000000}]}`

// ledgerOther is a second good ledger, told apart from ledgerGood by its next counter.
const ledgerOther = `{"v":1,"next":9,"rows":[]}`

var ledgerEpoch = time.Date(2026, 12, 21, 18, 0, 0, 0, time.UTC)

// plantLedger makes a released seat directory of the world's team for session, holding body as
// its work.json with at as the file's modification time, and returns the directory.
func (w *world) plantLedger(session, body string, at time.Time) string {
	w.t.Helper()
	claim, err := NewClaim()
	if err != nil {
		w.t.Fatal(err)
	}
	dir := w.store.store.ReleasedSession(mustSession(w.t, session), w.seat.Team, claim).Dir()
	path := dir + "/" + "work.json"
	writeFile(w.t, path, body)
	if err := os.Chtimes(path, at, at); err != nil {
		w.t.Fatal(err)
	}
	return dir
}

// A ledger written in a session's seat directory survives that session's release and next take.
func TestATakeCarriesTheLedgerOfTheSessionsReleasedSeat(t *testing.T) {
	w := newWorld(t)
	w.seed()
	first := w.take("s1")
	writeFile(t, first.Dir+"/work.json", ledgerGood)
	writeFile(t, first.Dir+"/notes.txt", "not the ledger")
	if err := w.release("s1", false); err != nil {
		t.Fatal(err)
	}
	second := w.take("s1")
	if got := w.readFile(second.Dir + "/work.json"); got != ledgerGood {
		t.Fatalf("the new seat directory's ledger is %q, want the released one", got)
	}
	if fi, err := os.Stat(second.Dir + "/work.json"); err != nil || fi.Mode().Perm() != 0o600 {
		t.Errorf("the carried ledger is %v, %v; want a file of mode 0600", fi, err)
	}
	if exists(t, second.Dir+"/notes.txt") {
		t.Error("a file other than work.json was carried")
	}
	if _, err := memberstate.DecodeWork([]byte(w.readFile(second.Dir + "/work.json"))); err != nil {
		t.Errorf("the carried ledger does not decode: %v", err)
	}
}

// A release for good carries as a leave does: the same session taking the same team again finds its ledger.
func TestATakeCarriesTheLedgerAfterALeave(t *testing.T) {
	w := newWorld(t)
	w.seed()
	first := w.take("s1")
	writeFile(t, first.Dir+"/work.json", ledgerGood)
	if err := w.release("s1", true); err != nil {
		t.Fatal(err)
	}
	second := w.take("s1")
	if got := w.readFile(second.Dir + "/work.json"); got != ledgerGood {
		t.Fatalf("after a leave the new ledger is %q, want the released one", got)
	}
}

// Newest is by the ledger file's modification time: the claim id is random and orders nothing.
func TestATakeCarriesTheNewestOfTwoReleasedLedgers(t *testing.T) {
	w := newWorld(t)
	w.seed()
	w.plantLedger("s1", ledgerGood, ledgerEpoch)
	w.plantLedger("s1", ledgerOther, ledgerEpoch.Add(time.Hour))
	w.plantLedger("s1", ledgerGood, ledgerEpoch.Add(-time.Hour))
	taken := w.take("s1")
	if got := w.readFile(taken.Dir + "/work.json"); got != ledgerOther {
		t.Fatalf("the carried ledger is %q, want the newest one", got)
	}
}

// A second release in a row leaves a released directory with no ledger; it is skipped, so the
// ledger the first one saved is not lost to the second restart.
func TestATakeSkipsAReleasedDirectoryThatHasNoLedger(t *testing.T) {
	w := newWorld(t)
	w.seed()
	w.plantLedger("s1", ledgerGood, ledgerEpoch)
	claim, err := NewClaim()
	if err != nil {
		t.Fatal(err)
	}
	newer := w.store.store.ReleasedSession(mustSession(t, "s1"), w.seat.Team, claim).Dir()
	writeFile(t, newer+"/token", "gone")
	if err := os.Chtimes(newer, ledgerEpoch.Add(time.Hour), ledgerEpoch.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	taken := w.take("s1")
	if got := w.readFile(taken.Dir + "/work.json"); got != ledgerGood {
		t.Fatalf("the carried ledger is %q, want the older directory's", got)
	}
}

// Another session's or another team's released directory is never read, and no directory at all
// leaves the ledger absent, which reads as empty: no migration.
func TestATakeUsesOnlyTheSameSessionAndTeam(t *testing.T) {
	w := newWorld(t)
	w.seed()
	w.plantLedger("s2", ledgerGood, ledgerEpoch)
	other, err := paths.ParseTeamID("other")
	if err != nil {
		t.Fatal(err)
	}
	claim, err := NewClaim()
	if err != nil {
		t.Fatal(err)
	}
	foreign := w.store.store.ReleasedSession(mustSession(t, "s1"), other, claim).Dir()
	writeFile(t, foreign+"/work.json", ledgerGood)
	taken := w.take("s1")
	if exists(t, taken.Dir+"/work.json") {
		t.Fatal("a ledger of another session or team was carried")
	}
}

func TestATakeWithNothingReleasedLeavesTheLedgerAbsent(t *testing.T) {
	w := newWorld(t)
	w.seed()
	taken := w.take("s1")
	if exists(t, taken.Dir+"/work.json") {
		t.Fatal("a ledger appeared from nothing")
	}
}

// The released directory is what a container could write to, so a ledger that is not a ledger
// stops the take by name, before held/ is made and before a token is minted. The newest ledger is
// the one judged: an older good one is not a fallback, since that would skip a failure.
func TestATakeRefusesALedgerItCannotTrust(t *testing.T) {
	for name, plant := range map[string]func(w *world, dir string){
		"not json": func(w *world, dir string) { writeFile(w.t, dir+"/work.json", "{not json") },
		"oversize": func(w *world, dir string) {
			writeFile(w.t, dir+"/work.json", strings.Repeat("x", memberstate.MaxWork+1))
		},
		"a link": func(w *world, dir string) {
			writeFile(w.t, w.home+"/elsewhere/ledger", ledgerGood)
			if err := os.Remove(dir + "/work.json"); err != nil {
				w.t.Fatal(err)
			}
			if err := os.Symlink(w.home+"/elsewhere/ledger", dir+"/work.json"); err != nil {
				w.t.Fatal(err)
			}
		},
		"a directory": func(w *world, dir string) {
			if err := os.Remove(dir + "/work.json"); err != nil {
				w.t.Fatal(err)
			}
			if err := os.MkdirAll(dir+"/work.json", 0o700); err != nil {
				w.t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			w.seed()
			w.plantLedger("s1", ledgerGood, ledgerEpoch)
			bad := w.plantLedger("s1", ledgerGood, ledgerEpoch.Add(time.Hour))
			plant(w, bad)
			_, err := w.tryTake("s1", StateActive)
			if !errors.Is(err, ErrLedgerCarry) || !strings.Contains(err.Error(), bad) {
				t.Fatalf("a take over %s: %v, want ErrLedgerCarry naming %s", name, err, bad)
			}
			if exists(t, w.pool().Held()) {
				t.Error("held/ was made for a take that was refused")
			}
			if exists(t, w.sessionSeat("s1").Dir()) {
				t.Error("a seat directory was made for a take that was refused")
			}
		})
	}
}
