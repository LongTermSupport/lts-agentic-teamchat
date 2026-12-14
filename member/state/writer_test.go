package state

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	failed "github.com/LongTermSupport/lts-agentic-teamchat/internal/failures"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/homefs"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/lock"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
)

// heldSeat is w's seat taken under a keeper lock.
func heldSeat(t *testing.T, w *world) *lock.SeatLock {
	t.Helper()
	k, err := lock.TakeKeeper(t.Context(), noSleep{}, w.root, w.run)
	check(t, err)
	t.Cleanup(func() { check(t, k.Release()) })
	seat, err := k.TakeSeat(t.Context(), w.root, w.seat)
	check(t, err)
	return seat
}

func newWriter(t *testing.T, w *world, l *lock.SeatLock) *StoreWriter {
	t.Helper()
	sw, err := NewStoreWriter(w.root, l)
	check(t, err)
	t.Cleanup(func() { check(t, sw.Close()) })
	return sw
}

func TestStoreWriterWritesAndLoads(t *testing.T) {
	w := newWorld(t)
	l := heldSeat(t, w)
	t.Cleanup(func() { check(t, l.Close()) })
	sw := newWriter(t, w, l)
	if _, err := sw.Load(); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("Load of no store = %v, want fs.ErrNotExist", err)
	}
	s := sampleStore(t)
	check(t, sw.Write(s))
	got, err := sw.Load()
	check(t, err)
	want, err := s.encode()
	check(t, err)
	again, err := got.encode()
	check(t, err)
	if string(again) != string(want) {
		t.Fatalf("Load = %s, want %s", again, want)
	}
	info, err := os.Stat(w.seat.Store())
	check(t, err)
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("the store's mode = %v, want 0600", info.Mode().Perm())
	}
	got.AddLedger(Ledger{ID: eventID(9), Room: s.Ledger[0].Room, Item: s.Ledger[0].Item, From: otherID, AtMS: 21})
	check(t, sw.Write(got))
	loaded, err := sw.Load()
	check(t, err)
	if len(loaded.Ledger) != len(s.Ledger)+1 {
		t.Fatalf("the second write was not loaded: %+v", loaded.Ledger)
	}
}

func TestStoreWriterRefusesAnInvalidStore(t *testing.T) {
	w := newWorld(t)
	l := heldSeat(t, w)
	t.Cleanup(func() { check(t, l.Close()) })
	sw := newWriter(t, w, l)
	s := sampleStore(t)
	s.UserID = "nobody"
	if err := sw.Write(s); !errors.Is(err, ErrInvalid) {
		t.Fatalf("an invalid store was written: %v", err)
	}
	if _, err := os.Stat(w.seat.Store()); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("a refused write left a file: %v", err)
	}
}

func TestStoreWriterNeedsTheLock(t *testing.T) {
	w := newWorld(t)
	if _, err := NewStoreWriter(w.root, nil); !errors.Is(err, ErrNoLock) {
		t.Fatalf("NewStoreWriter(nil) = %v, want ErrNoLock", err)
	}
	l := heldSeat(t, w)
	sw := newWriter(t, w, l)
	check(t, l.Close())
	if err := sw.Write(sampleStore(t)); !errors.Is(err, lock.ErrReleased) {
		t.Fatalf("Write after the lock was closed = %v, want ErrReleased", err)
	}
	if _, err := os.Stat(w.seat.Store()); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("a write after release left a file: %v", err)
	}
	if _, err := NewStoreWriter(w.root, l); !errors.Is(err, lock.ErrReleased) {
		t.Fatalf("NewStoreWriter of a closed lock = %v, want ErrReleased", err)
	}
}

// LN8: Remove deletes store.json and only it; seat.lock stays the same inode, still held.
func TestStoreWriterRemoveDeletesTheStoreAlone(t *testing.T) {
	w := newWorld(t)
	l := heldSeat(t, w)
	t.Cleanup(func() { check(t, l.Close()) })
	sw := newWriter(t, w, l)
	check(t, sw.Write(sampleStore(t)))
	before, err := os.Stat(w.seat.Lock())
	check(t, err)
	check(t, sw.Remove())
	if _, statErr := os.Stat(w.seat.Store()); !errors.Is(statErr, fs.ErrNotExist) {
		t.Fatalf("the store is still there: %v", statErr)
	}
	after, err := os.Stat(w.seat.Lock())
	check(t, err)
	if !os.SameFile(before, after) {
		t.Fatal("seat.lock is not the same inode")
	}
	check(t, l.Held())
	if err := sw.Remove(); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("a second Remove = %v, want fs.ErrNotExist", err)
	}
}

func TestStoreWriterRemoveNeedsTheLock(t *testing.T) {
	w := newWorld(t)
	l := heldSeat(t, w)
	sw := newWriter(t, w, l)
	check(t, sw.Write(sampleStore(t)))
	check(t, l.Close())
	if err := sw.Remove(); !errors.Is(err, lock.ErrReleased) {
		t.Fatalf("Remove after the lock was closed = %v, want ErrReleased", err)
	}
	if _, err := os.Stat(w.seat.Store()); err != nil {
		t.Fatalf("a refused Remove removed the store: %v", err)
	}
}

func TestStoreWriterRefusesAnotherTeam(t *testing.T) {
	w := newWorld(t)
	l := heldSeat(t, w)
	t.Cleanup(func() { check(t, l.Close()) })
	sw := newWriter(t, w, l)
	beta, err := paths.ParseTeamID("beta")
	check(t, err)
	other := NewStore(beta, "@repo.2+site.podman:beta.teamchat.internal", StoreRun{ID: runID(t), StartedMS: 1}, Gate{})
	var inv *InvalidError
	if werr := sw.Write(other); !errors.As(werr, &inv) || inv.Code != CodeSeat {
		t.Fatalf("a store of another team = %v, want code seat", werr)
	}
	data, err := other.encode()
	check(t, err)
	check(t, w.root.Replace(w.seat.Store(), data, 0o600))
	if _, err := sw.Load(); !errors.As(err, &inv) || inv.Code != CodeSeat {
		t.Fatalf("Load of another team's store = %v, want code seat", err)
	}
}

func TestStoreWriterRefusesAStoreNotTheCallers(t *testing.T) {
	w := newWorld(t)
	l := heldSeat(t, w)
	t.Cleanup(func() { check(t, l.Close()) })
	sw := newWriter(t, w, l)
	check(t, sw.Write(sampleStore(t)))
	if _, err := sw.Load(); err != nil {
		t.Fatalf("Load of the caller's own store = %v", err)
	}
	w.giveAway(w.seat.Store())
	if _, err := sw.Load(); !errors.Is(err, homefs.ErrConfig) {
		t.Fatalf("Load of another uid's store = %v, want ErrConfig", err)
	}
}

// TestWriteReplacesAMemberFile holds the plain writer every file but the store goes through.
func TestWriteReplacesAMemberFile(t *testing.T) {
	w := newWorld(t)
	full := w.seat.Dir() + "/record.json"
	check(t, Write(w.root, full, LockRecord{Run: runID(t), StartedMS: 4}))
	got, err := Read(w.root, full, MaxLockRecord, DecodeLockRecord)
	if err != nil || got.StartedMS != 4 {
		t.Fatalf("Read after Write = %+v, %v", got, err)
	}
	info, err := os.Stat(full)
	check(t, err)
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("the file's mode = %v, want 0600", info.Mode().Perm())
	}
	if err := Write(w.root, full, LockRecord{StartedMS: 4}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("an invalid file was written: %v", err)
	}
}

// MS2, LK3: a seat directory replaced after the seat was taken holds a seat.lock nobody holds,
// so no writer is made over it and no store is written there.
func TestStoreWriterRefusesASeatDirectoryNotItsLocks(t *testing.T) {
	w := newWorld(t)
	l := heldSeat(t, w)
	t.Cleanup(func() { check(t, l.Close()) })
	check(t, os.Rename(w.seat.Dir(), w.seat.Dir()+".old"))
	check(t, w.root.MkdirAll(w.seat.Dir()))
	check(t, os.WriteFile(w.seat.Lock(), nil, 0o600))
	if _, err := NewStoreWriter(w.root, l); !errors.Is(err, homefs.ErrConfig) {
		t.Fatalf("NewStoreWriter over a replaced seat directory = %v, want ErrConfig", err)
	}
	if _, err := os.Stat(w.seat.Store()); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("a refused writer left a store: %v", err)
	}
}

func TestStoreWriterNeedsAPrivateSeatDirectory(t *testing.T) {
	w := newWorld(t)
	l := heldSeat(t, w)
	t.Cleanup(func() { check(t, l.Close()) })
	check(t, os.Chmod(w.seat.Dir(), 0o750))
	if _, err := NewStoreWriter(w.root, l); !errors.Is(err, homefs.ErrConfig) {
		t.Fatalf("NewStoreWriter over a 0750 seat = %v, want ErrConfig", err)
	}
}

// AddFailures writes the seat's failed delivery records beside its store, while the lock is held
// and not after.
func TestStoreWriterAddsFailuresWhileTheLockIsHeld(t *testing.T) {
	w := newWorld(t)
	l := heldSeat(t, w)
	sw := newWriter(t, w, l)
	team, err := paths.ParseTeamID(filepath.Base(w.seat.Dir()))
	check(t, err)
	rec := failed.Record{
		V: failed.Version, Team: team.String(), Seat: "myrepo.2+desk.podman", Reason: failed.ReasonBounced,
		AtMS: 1_700_000_000_000, Item: eventID(1),
	}
	aside, err := sw.AddFailures(rec.AtMS, rec)
	check(t, err)
	if aside != "" {
		t.Fatalf("a clean seat set a file aside: %q", aside)
	}
	got, dropped, err := failed.Load(w.root, w.seat, team, rec.AtMS)
	check(t, err)
	if len(dropped) != 0 || len(got) != 1 || got[0] != rec {
		t.Fatalf("loaded %+v (dropped %v), want %+v", got, dropped, rec)
	}
	if _, err := os.Stat(w.seat.Store()); err == nil {
		t.Fatal("the failures write touched the store")
	}
	check(t, l.Close())
	if _, err := sw.AddFailures(rec.AtMS, rec); err == nil {
		t.Fatal("a failure was written after the lock closed")
	}
}

// A failures file that does not read cleanly never stops a write: it is kept aside, named in the
// answer, and the record goes to a fresh file.
func TestStoreWriterSetsACorruptFailuresFileAside(t *testing.T) {
	w := newWorld(t)
	l := heldSeat(t, w)
	t.Cleanup(func() { check(t, l.Close()) })
	sw := newWriter(t, w, l)
	team, err := paths.ParseTeamID(filepath.Base(w.seat.Dir()))
	check(t, err)
	check(t, os.WriteFile(failed.Path(w.seat), []byte("not a record\n"), 0o600))
	rec := failed.Record{
		V: failed.Version, Team: team.String(), Seat: "myrepo.2+desk.podman", Reason: failed.ReasonBounced,
		AtMS: 1_700_000_000_000, Item: eventID(1),
	}
	aside, err := sw.AddFailures(rec.AtMS, rec)
	check(t, err)
	if aside != w.seat.FailuresAside(rec.AtMS) {
		t.Fatalf("aside %q, want %q", aside, w.seat.FailuresAside(rec.AtMS))
	}
	kept, err := os.ReadFile(aside)
	check(t, err)
	if string(kept) != "not a record\n" {
		t.Fatalf("the set-aside file holds %q", kept)
	}
	got, dropped, err := failed.Load(w.root, w.seat, team, rec.AtMS)
	check(t, err)
	if len(dropped) != 0 || len(got) != 1 || got[0] != rec {
		t.Fatalf("loaded %+v (dropped %v), want %+v", got, dropped, rec)
	}
}
