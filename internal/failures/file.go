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
// and seat, and replaces the file whole (a temp file renamed over it). The record is an add-on
// and must not stop the store it sits beside, so a file of the member's own that does not read
// cleanly (a line dropped, or a file the reader refuses) is moved aside whole to
// Seat.FailuresAside(nowMS), and the records go to a fresh file; aside is that name, "" when
// nothing was set aside, for the caller to report. It is whether any record was added.
func Append(root *homefs.Root, seat paths.Seat, team paths.TeamID, nowMS int64, add ...Record) (added bool, aside string, err error) {
	for _, r := range add {
		if err := Validate(r, team, nowMS); err != nil {
			return false, "", fmt.Errorf("failures: refusing to write a record: %w", err)
		}
	}
	list, dropped, err := Load(root, seat, team, nowMS)
	if err != nil && !errors.Is(err, homefs.ErrConfig) {
		return false, "", err
	}
	if err != nil || len(dropped) > 0 {
		aside = seat.FailuresAside(nowMS)
		if err := root.Rename(seat.Failures(), aside); err != nil {
			return false, "", fmt.Errorf("failures: set %s aside: %w", seat.Failures(), err)
		}
		list = nil
	}
	for _, r := range add {
		var one bool
		if list, one = Add(list, r); one {
			added = true
		}
	}
	if !added {
		return false, aside, nil
	}
	var b bytes.Buffer
	if err := Encode(&b, list); err != nil {
		return false, aside, err
	}
	if err := root.Replace(seat.Failures(), b.Bytes(), fileMode); err != nil {
		return false, aside, fmt.Errorf("failures: write %s: %w", seat.Failures(), err)
	}
	return true, aside, nil
}
