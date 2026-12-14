package failures

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"slices"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/homefs"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
)

// fileMode is the failures file's mode.
const fileMode = 0o600

// Load reads seat's failures file through root, the seat's directory. A missing file is no
// records. Each line is validated against team and nowMS: a line that fails is dropped and named
// in dropped, and only the newest MaxRecords are kept. A file over MaxFile, a link or another
// user's file is an error: the store is unreadable.
func Load(root *homefs.Root, seat paths.Seat, team paths.TeamID, nowMS int64) (recs []Record, dropped []string, err error) {
	path := seat.Failures()
	f, err := root.Read(path, MaxFile)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, fmt.Errorf("failures: read %s: %w", path, err)
	}
	recs, dropped = parse(f.Data, team, nowMS, path)
	return recs, dropped, nil
}

// parse is data's valid records, newest MaxRecords, and a name for each line it dropped.
func parse(data []byte, team paths.TeamID, nowMS int64, path string) ([]Record, []string) {
	var (
		recs    []Record
		dropped []string
	)
	for i, line := range bytes.Split(data, []byte("\n")) {
		if len(line) == 0 {
			continue
		}
		bad := func(why error) { dropped = append(dropped, fmt.Sprintf("%s: line %d dropped: %v", path, i+1, why)) }
		if len(line) > MaxLine {
			bad(fmt.Errorf("longer than %d bytes", MaxLine))
			continue
		}
		var r Record
		if err := json.Unmarshal(line, &r); err != nil {
			bad(errors.New("not a record"))
			continue
		}
		if err := Validate(r, team, nowMS); err != nil {
			bad(err)
			continue
		}
		recs = append(recs, r)
	}
	slices.SortStableFunc(recs, cmpRecords)
	if over := len(recs) - MaxRecords; over > 0 {
		recs = recs[over:]
	}
	return recs, dropped
}

// Append adds add to seat's failures file through root, the seat's directory, each once per item
// and seat, and replaces the file whole (a temp file renamed over it). The file is the member's
// own, so one that does not read cleanly is an error and nothing is written. It is whether any
// record was added.
func Append(root *homefs.Root, seat paths.Seat, team paths.TeamID, nowMS int64, add ...Record) (bool, error) {
	list, dropped, err := Load(root, seat, team, nowMS)
	if err != nil {
		return false, err
	}
	if len(dropped) > 0 {
		return false, fmt.Errorf("failures: %s is not a clean file of this member's: %s", seat.Failures(), dropped[0])
	}
	changed := false
	for _, r := range add {
		if err := Validate(r, team, nowMS); err != nil {
			return false, fmt.Errorf("failures: refusing to write a record: %w", err)
		}
		var added bool
		if list, added = Add(list, r); added {
			changed = true
		}
	}
	if !changed {
		return false, nil
	}
	var b bytes.Buffer
	if err := Encode(&b, list); err != nil {
		return false, err
	}
	if err := root.Replace(seat.Failures(), b.Bytes(), fileMode); err != nil {
		return false, fmt.Errorf("failures: write %s: %w", seat.Failures(), err)
	}
	return true, nil
}
