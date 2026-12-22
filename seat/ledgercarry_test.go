package seat

import (
	"errors"
	"os"
	"strings"
	"syscall"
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
	return w.plantLedgerClaim(session, claim.String(), body, at)
}

// plantLedgerClaim is plantLedger with the claim id's text chosen, so a test can fix the names the
// released directories sort by.
func (w *world) plantLedgerClaim(session, claimText, body string, at time.Time) string {
	w.t.Helper()
	claim, err := paths.ParseClaimID(claimText)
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
	ledger, token := statOf(t, second.Dir+"/work.json"), statOf(t, second.Dir+"/token")
	if ledger.Uid != token.Uid || ledger.Gid != token.Gid {
		t.Errorf("the carried ledger is owned by %d:%d, the token by %d:%d", ledger.Uid, ledger.Gid, token.Uid, token.Gid)
	}
	if exists(t, second.Dir+"/notes.txt") {
		t.Error("a file other than work.json was carried")
	}
	if _, err := memberstate.DecodeWork([]byte(w.readFile(second.Dir + "/work.json"))); err != nil {
		t.Errorf("the carried ledger does not decode: %v", err)
	}
}

// statOf is a file's raw status, for its owner.
func statOf(t *testing.T, path string) *syscall.Stat_t {
	t.Helper()
	fi, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		t.Fatalf("%s has no raw status", path)
	}
	return st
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

// The released directory is what a container could write to, so a ledger that is not a ledger is
// not carried. It must not stop the seat starting either: a seat that cannot start is worse than a
// ledger the owner can still recover from the released directory. The take goes on with an empty
// ledger, leaves the bad file where it is, and says so by name in Taken.LedgerNotice. The newest
// ledger is the one judged: an older good one is not a fallback, which would hand the session an
// out-of-date record as the latest.
func TestATakeWithALedgerItCannotTrustStartsEmptyAndSaysSo(t *testing.T) {
	for name, plant := range badLedgers {
		t.Run(name, func(t *testing.T) { checkBadLedgerStartsEmpty(t, plant) })
	}
}

// badLedgers are the ways a released work.json is not a ledger the take can trust, each made in
// place of the good ledger of the released directory dir.
var badLedgers = map[string]func(w *world, dir string){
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
	"a released directory that is a link": func(w *world, dir string) {
		elsewhere := w.home + "/elsewhere-dir"
		if err := os.Rename(dir, elsewhere); err != nil {
			w.t.Fatal(err)
		}
		if err := os.Symlink(elsewhere, dir); err != nil {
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
}

// checkBadLedgerStartsEmpty plants a bad ledger as the newest of two released ones and holds the
// take to starting with no ledger, a notice naming the bad one, and the file left in place.
func checkBadLedgerStartsEmpty(t *testing.T, plant func(w *world, dir string)) {
	t.Helper()
	w := newWorld(t)
	w.seed()
	w.plantLedger("s1", ledgerGood, ledgerEpoch)
	bad := w.plantLedger("s1", ledgerGood, ledgerEpoch.Add(time.Hour))
	plant(w, bad)
	taken, err := w.tryTake("s1", StateActive)
	if err != nil {
		t.Fatalf("the take stopped the seat starting: %v", err)
	}
	if !strings.Contains(taken.LedgerNotice, bad) || !strings.Contains(taken.LedgerNotice, "work.json") {
		t.Errorf("the notice %q does not name the released ledger %s", taken.LedgerNotice, bad)
	}
	if exists(t, taken.Dir+"/work.json") {
		t.Error("a ledger was written for a take that could not trust the released one")
	}
	if !exists(t, taken.Dir+"/token") {
		t.Error("the seat directory was not made")
	}
	if !exists(t, bad+"/work.json") {
		t.Error("the released file was moved or removed: the owner can no longer recover it")
	}
}

// A take with nothing wrong says nothing.
func TestATakeWithAGoodLedgerGivesNoNotice(t *testing.T) {
	w := newWorld(t)
	w.seed()
	w.plantLedger("s1", ledgerGood, ledgerEpoch)
	if taken := w.take("s1"); taken.LedgerNotice != "" {
		t.Fatalf("a notice for a good ledger: %q", taken.LedgerNotice)
	}
}

// Equal times go to the first by name: the released directories are looked at in sorted order and
// only a strictly newer ledger replaces the one held, so the choice does not depend on how the
// directory lists.
func TestATakeBreaksATieByTheFirstNameAndNotByTheListing(t *testing.T) {
	w := newWorld(t)
	w.seed()
	w.plantLedgerClaim("s1", "00000000000000b2", ledgerOther, ledgerEpoch)
	w.plantLedgerClaim("s1", "00000000000000a1", ledgerGood, ledgerEpoch)
	taken := w.take("s1")
	if got := w.readFile(taken.Dir + "/work.json"); got != ledgerGood {
		t.Fatalf("the carried ledger is %q, want the first by name", got)
	}
}

// Nothing a take does touches a work.json that is already in the session's seat directory: a take
// into a session that has the team's seat directory is refused before anything is carried.
func TestATakeNeverTouchesALedgerAlreadyInTheSeatDirectory(t *testing.T) {
	w := newWorld(t)
	w.seed()
	first := w.take("s1")
	writeFile(t, first.Dir+"/work.json", ledgerOther)
	w.plantLedger("s1", ledgerGood, ledgerEpoch)
	if _, err := w.tryTake("s1", StateActive); !errors.Is(err, ErrHeld) {
		t.Fatalf("a second take into the same session: %v, want ErrHeld", err)
	}
	if got := w.readFile(first.Dir + "/work.json"); got != ledgerOther {
		t.Fatalf("the live ledger became %q", got)
	}
}

// The notice is written as one line of its own, and nothing is written when there is none.
func TestTheLedgerNoticeIsWrittenOnALineOfItsOwn(t *testing.T) {
	var out strings.Builder
	if err := (Taken{LedgerNotice: "the released ledger x could not be carried"}).WriteLedgerNotice(&out); err != nil {
		t.Fatal(err)
	}
	if got := out.String(); got != "the released ledger x could not be carried\n" {
		t.Fatalf("the notice was written as %q", got)
	}
	out.Reset()
	if err := (Taken{}).WriteLedgerNotice(&out); err != nil || out.Len() != 0 {
		t.Fatalf("a take with no notice wrote %q, %v", out.String(), err)
	}
}
