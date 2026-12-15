package health

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/teamlock"
)

func TestStatfsSpace(t *testing.T) {
	free, total, err := StatfsSpace{Path: t.TempDir()}.Space()
	if err != nil || total <= 0 || free < 0 || free > total {
		t.Fatalf("Space = %d, %d, %v", free, total, err)
	}
	if _, _, err := (StatfsSpace{Path: filepath.Join(t.TempDir(), "none")}).Space(); err == nil {
		t.Fatal("a missing path has free space")
	}
}

// statfs(2) counts blocks in units of the fragment size, Frsize; Bsize is only the preferred I/O
// size (issue 138). A filesystem whose two differ is sized by the first.
func TestSpaceOfSizesTheCountsByTheFragmentSize(t *testing.T) {
	st := unix.Statfs_t{Bsize: 4096, Frsize: 1024, Blocks: 100, Bavail: 40}
	free, total, err := spaceOf("/var/lib", st)
	if err != nil || free != 40*1024 || total != 100*1024 {
		t.Fatalf("spaceOf = %d, %d, %v, want %d, %d", free, total, err, 40*1024, 100*1024)
	}
}

func TestSpaceOfRefusesWhatItCannotSize(t *testing.T) {
	for name, st := range map[string]unix.Statfs_t{
		"no fragment size, though a block size":  {Bsize: 4096, Blocks: 1, Bavail: 1},
		"a negative fragment size":               {Bsize: 4096, Frsize: -1, Blocks: 1, Bavail: 1},
		"a total past an int64":                  {Frsize: 4096, Blocks: math.MaxInt64, Bavail: 1},
		"a free count past an int64":             {Frsize: 1, Blocks: 1, Bavail: math.MaxInt64 + 1},
		"a total past an int64 at one byte each": {Frsize: 1, Blocks: math.MaxInt64 + 1, Bavail: 1},
	} {
		if free, total, err := spaceOf("/var/lib", st); err == nil {
			t.Errorf("%s: spaceOf = %d, %d, nil, want an error", name, free, total)
		}
	}
}

func TestTeamLocks(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "teamchat-admin")
	locks := TeamLocks{Dir: dir, Clock: &clock{now: t0}}
	team := id(t, "alpha")
	held, err := locks.TryLock(t.Context(), team)
	if err != nil {
		t.Fatalf("TryLock: %v", err)
	}
	line, err := os.ReadFile(filepath.Clean(filepath.Join(dir, "team-alpha.lock")))
	if err != nil || !strings.HasPrefix(string(line), "health alpha pid=") {
		t.Fatalf("holder line %q, %v", line, err)
	}
	if _, err := locks.TryLock(t.Context(), team); !errors.Is(err, teamlock.ErrBusy) {
		t.Fatalf("second TryLock = %v, want busy", err)
	}
	if err := held.Release(); err != nil {
		t.Fatal(err)
	}
}
