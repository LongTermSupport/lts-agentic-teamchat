package seat

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"golang.org/x/sys/unix"

	"github.com/LongTermSupport/lts-agentic-teamchat/paths"

	memberstate "github.com/LongTermSupport/lts-agentic-teamchat/member/state"
)

// claimTextLen is the length of a claim id's text, which ends a released directory's name.
const claimTextLen = 16

// ledgerName is the work ledger's file in a seat directory: the one file a take carries from a
// released directory to the new one.
const ledgerName = "work.json"

// releasedLedger is the work ledger a take carries into a session's new seat directory (issue
// 178): the work.json of the newest released seat directory of the same session and team that has
// one, by the ledger file's modification time, since a claim id is random and orders nothing. It
// is nil with no error when no released directory has a ledger, which leaves the ledger absent as
// it always was.
//
// A released directory is a copy a container could write to, so its ledger is untrusted input:
// opened through no link, read to the ledger's cap, and accepted only if it decodes as a ledger.
// The newest ledger is the one judged, and one that fails stops the take with ErrLedgerCarry
// naming its directory: falling back to an older ledger would skip a failure and hand the session
// an out-of-date record as though it were the latest.
func (s *Store) releasedLedger(session paths.SessionName, team paths.TeamID) ([]byte, error) {
	parent := s.store.ReleasedSessions(session)
	names, err := s.root.entries(parent)
	if errors.Is(err, unix.ENOENT) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("%w: %s: %w", ErrLedgerCarry, parent, err)
	}
	dir, err := s.newestLedgerDir(parent, names, team)
	if err != nil || dir == "" {
		return nil, err
	}
	data, err := s.root.read(dir+"/"+ledgerName, memberstate.MaxWork)
	if err == nil {
		_, err = memberstate.DecodeWork(data)
	}
	if err != nil {
		return nil, fmt.Errorf("%w: %s: %w", ErrLedgerCarry, dir, err)
	}
	return data, nil
}

// newestLedgerDir is the released directory among names, of team, whose ledger file is the newest;
// empty when none has one. Of equal times the first by name wins, so the choice does not depend on
// the order the directory lists in.
func (s *Store) newestLedgerDir(parent string, names []string, team paths.TeamID) (string, error) {
	prefix := team.String() + "-"
	var newest string
	var newestAt time.Time
	for _, name := range names {
		claim, ok := strings.CutPrefix(name, prefix)
		if !ok || len(claim) != claimTextLen {
			continue
		}
		if _, err := paths.ParseClaimID(claim); err != nil {
			continue
		}
		dir := parent + "/" + name
		at, found, err := s.root.modTime(dir + "/" + ledgerName)
		if err != nil {
			return "", fmt.Errorf("%w: %s: %w", ErrLedgerCarry, dir, err)
		}
		if found && (newest == "" || at.After(newestAt)) {
			newest, newestAt = dir, at
		}
	}
	return newest, nil
}

// modTime is the modification time of what full names, a link read as the link itself, and whether
// there is anything: a name that is absent, or whose directory is not one, has none.
func (d *dir) modTime(full string) (time.Time, bool, error) {
	var at time.Time
	found := false
	err := d.inParent(full, func(parent int, name string) error {
		var st unix.Stat_t
		if err := unix.Fstatat(parent, name, &st, unix.AT_SYMLINK_NOFOLLOW); err != nil {
			return err
		}
		at, found = time.Unix(st.Mtim.Sec, st.Mtim.Nsec), true
		return nil
	})
	if errors.Is(err, unix.ENOENT) || errors.Is(err, unix.ENOTDIR) {
		return time.Time{}, false, nil
	}
	return at, found, err
}
