package kit

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"

	"github.com/LongTermSupport/lts-agentic-go-kit/fsx"
)

// lockName is the file in a kit root whose flock serialises everything that changes the root's
// kits: placing one, and pruning.
const lockName = ".prune.lock"

// currentName is the link in a kit root that names the kit in use.
const currentName = "current"

// ErrRootBusy is a kit root another process holds the lock of.
var ErrRootBusy = errors.New("the kit root is locked by another process")

// LockRoot takes root's lock, exclusive and without waiting: a root another holder has is
// ErrRootBusy. release frees it.
func LockRoot(root string) (release func() error, err error) {
	path := filepath.Join(root, lockName)
	fd, err := unix.Open(path, unix.O_RDWR|unix.O_CREAT|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0o600)
	if err != nil {
		return nil, fmt.Errorf("opening the kit root's lock %s: %w", path, err)
	}
	if err := unix.Flock(fd, unix.LOCK_EX|unix.LOCK_NB); err != nil {
		err = fmt.Errorf("locking the kit root %s: %w", root, err)
		if errors.Is(err, unix.EWOULDBLOCK) {
			err = fmt.Errorf("%w: %s", ErrRootBusy, root)
		}
		return nil, errors.Join(err, unix.Close(fd))
	}
	return func() error {
		return errors.Join(unix.Flock(fd, unix.LOCK_UN), unix.Close(fd))
	}, nil
}

// Plan is what pruning a kit root judged and did.
type Plan struct {
	Root     string
	Verdicts []Verdict
	// Removed is the kits actually removed, in the order they were.
	Removed []string
}

// Prune judges the kits of root. With apply false it only reads: nothing is locked or changed.
// With apply true it takes the root's lock first, judges again under it (the verdict acted on is
// the one taken under the lock), then removes each Removable kit in name order, looking at current
// again before each so a kit that became current is never removed. The first failure stops the run
// and is returned with the Plan so far. An error from the listing, the scan or the judgement
// removes nothing.
func Prune(root string, apply bool, scan func() ([]Use, error)) (plan Plan, err error) {
	plan.Root = root
	if apply {
		release, lockErr := LockRoot(root)
		if lockErr != nil {
			return plan, lockErr
		}
		defer func() { err = errors.Join(err, release()) }()
	}
	verdicts, err := judgeRoot(root, scan)
	if err != nil {
		return plan, err
	}
	plan.Verdicts = verdicts
	if !apply {
		return plan, nil
	}
	for _, v := range verdicts {
		if v.Keep != Removable {
			continue
		}
		cur, err := readCurrent(root)
		if err != nil {
			return plan, fmt.Errorf("before removing the kit %s: %w", v.Kit, err)
		}
		if cur == v.Kit {
			return plan, fmt.Errorf("not removing the kit %s: the root's current link now names it", v.Kit)
		}
		if err := os.RemoveAll(filepath.Join(root, v.Kit)); err != nil {
			return plan, fmt.Errorf("removing the kit %s: %w", v.Kit, err)
		}
		plan.Removed = append(plan.Removed, v.Kit)
	}
	return plan, nil
}

// judgeRoot lists root's kits, reads its current link, scans for uses and judges.
func judgeRoot(root string, scan func() ([]Use, error)) ([]Verdict, error) {
	kits, err := listKits(root)
	if err != nil {
		return nil, err
	}
	cur, err := readCurrent(root)
	if err != nil {
		return nil, err
	}
	uses, err := scan()
	if err != nil {
		return nil, fmt.Errorf("looking for the processes using a kit: %w", err)
	}
	return Judge(kits, cur, uses)
}

// listKits is the kit directories of root: direct child directories, never a link, a staging
// directory or a dot name.
func listKits(root string) ([]Entry, error) {
	list, err := os.ReadDir(root)
	if err != nil {
		return nil, fmt.Errorf("listing the kit root %s: %w", root, err)
	}
	var kits []Entry
	for _, e := range list {
		name := e.Name()
		if !e.Type().IsDir() || strings.HasPrefix(name, ".") || strings.HasSuffix(name, ".assembling") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			return nil, fmt.Errorf("looking at the kit %s: %w", name, err)
		}
		kits = append(kits, Entry{Name: name, Mod: info.ModTime()})
	}
	return kits, nil
}

// readCurrent is the kit root's current link's target, its last path element; "" when there is
// no link, which Judge refuses.
func readCurrent(root string) (string, error) {
	target, err := os.Readlink(filepath.Join(root, currentName))
	if err != nil {
		if fsx.Absent(err) {
			return "", nil
		}
		return "", fmt.Errorf("reading the kit root's current link: %w", err)
	}
	return filepath.Base(target), nil
}
