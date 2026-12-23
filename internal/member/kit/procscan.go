package kit

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"slices"
	"strconv"
	"strings"
)

// procReadCap is the most of one /proc file ScanUses reads; a longer file is an error.
const procReadCap = 1 << 20

// ScanUses finds the running processes that name a kit of the kit root: a process whose environment
// value or command-line word is a kit's directory or a path below it. proc is a /proc tree. A process
// that exits while it is read is skipped, since its absence is the answer; any other failure to look
// fails the whole scan, because a scan that could not look must not read as "nothing uses it".
func ScanUses(proc fs.FS, root string) ([]Use, error) {
	entries, err := fs.ReadDir(proc, ".")
	if err != nil {
		return nil, fmt.Errorf("list processes: %w", err)
	}
	var uses []Use
	for _, e := range entries {
		pid, convErr := strconv.Atoi(e.Name())
		if convErr != nil || pid < 0 {
			continue
		}
		kits, gone, scanErr := kitsOfProcess(proc, e.Name(), root)
		if scanErr != nil {
			return nil, scanErr
		}
		if gone {
			continue
		}
		for k := range kits {
			uses = append(uses, Use{PID: pid, Kit: k})
		}
	}
	slices.SortFunc(uses, func(a, b Use) int {
		return cmp.Or(cmp.Compare(a.PID, b.PID), cmp.Compare(a.Kit, b.Kit))
	})
	return uses, nil
}

// kitsOfProcess is the kits of root that process pid's environment and command line name; gone
// when the process exited while it was read.
func kitsOfProcess(proc fs.FS, pid, root string) (kits map[string]bool, gone bool, err error) {
	kits = map[string]bool{}
	for _, file := range []string{"environ", "cmdline"} {
		data, readErr := readCapped(proc, pid+"/"+file)
		if errors.Is(readErr, fs.ErrNotExist) {
			return nil, true, nil
		}
		if readErr != nil {
			return nil, false, readErr
		}
		for _, word := range bytes.Split(data, []byte{0}) {
			w := string(word)
			if file == "environ" {
				w = w[strings.IndexByte(w, '=')+1:]
			}
			if k, ok := kitNamed(root, w); ok {
				kits[k] = true
			}
		}
	}
	return kits, false, nil
}

// readCapped reads a file of the proc tree, and errors, naming it, when it is longer than the cap.
func readCapped(proc fs.FS, name string) ([]byte, error) {
	f, err := proc.Open(name)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", name, err)
	}
	data, readErr := io.ReadAll(io.LimitReader(f, procReadCap+1))
	closeErr := f.Close()
	if readErr != nil {
		return nil, fmt.Errorf("read %s: %w", name, readErr)
	}
	if closeErr != nil {
		return nil, fmt.Errorf("close %s: %w", name, closeErr)
	}
	if len(data) > procReadCap {
		return nil, fmt.Errorf("read %s: longer than %d bytes", name, procReadCap)
	}
	return data, nil
}

// kitNamed is the digest kit a path names: the first element below root, when the path is that
// directory or below it. The current link and a kit being assembled are not digest kits.
func kitNamed(root, path string) (string, bool) {
	rest, ok := strings.CutPrefix(path, root+"/")
	if !ok {
		return "", false
	}
	if i := strings.IndexByte(rest, '/'); i >= 0 {
		rest = rest[:i]
	}
	if rest == "" || rest == "current" || strings.HasSuffix(rest, ".assembling") {
		return "", false
	}
	return rest, true
}
