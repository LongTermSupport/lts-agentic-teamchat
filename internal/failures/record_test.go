package failures

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
)

const (
	testSeat  = "myrepo.2+desk.podman"
	testSeat2 = "myrepo.3+desk.podman"
	nowMS     = int64(1_800_000_000_000)
)

// item is a valid event ID made from n.
func item(n byte) string { return "$" + strings.Repeat(string('a'+n%26), 43) }

func rec(team string, it string, seat string, at int64) Record {
	return Record{V: Version, Team: team, Seat: seat, Reason: ReasonBounced, AtMS: at, Item: it}
}

// put adds r to list and fails the test when Add refuses it as a repeat.
func put(t *testing.T, list []Record, r Record) []Record {
	t.Helper()
	out, added := Add(list, r)
	if !added {
		t.Fatalf("Add refused %+v", r)
	}
	return out
}

func mustTeam(t *testing.T, s string) paths.TeamID {
	t.Helper()
	id, err := paths.ParseTeamID(s)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// The record has exactly the contract's six keys and nothing else, in a line of its own.
func TestEncodeIsOneLinePerRecordWithTheContractKeys(t *testing.T) {
	var b bytes.Buffer
	if err := Encode(&b, []Record{rec("t1", item(1), testSeat, 5), rec("t1", item(2), testSeat2, 6)}); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSuffix(b.String(), "\n"), "\n")
	if len(lines) != 2 || !strings.HasSuffix(b.String(), "\n") {
		t.Fatalf("encoded %q", b.String())
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(lines[0]), &m); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"v", "team", "seat", "reason", "at_ms", "item"} {
		if _, ok := m[k]; !ok {
			t.Errorf("key %s missing from %s", k, lines[0])
		}
	}
	if len(m) != 6 {
		t.Fatalf("keys %v, want exactly six", m)
	}
}

func TestValidateRefusesWhatTheReaderDoesNotTrust(t *testing.T) {
	team := mustTeam(t, "t1")
	good := rec("t1", item(1), testSeat, 5)
	if err := Validate(good, team); err != nil {
		t.Fatalf("a good record: %v", err)
	}
	bad := map[string]Record{
		"version":       {V: 2, Team: "t1", Seat: testSeat, Reason: ReasonBounced, AtMS: 5, Item: item(1)},
		"other team":    rec("t2", item(1), testSeat, 5),
		"nickname seat": rec("t1", item(1), "devops", 5),
		"user id seat":  rec("t1", item(1), "@a:b.c", 5),
		"unknown":       {V: Version, Team: "t1", Seat: testSeat, Reason: "other", AtMS: 5, Item: item(1)},
		"zero time":     rec("t1", item(1), testSeat, 0),
		"not an item":   rec("t1", "$short", testSeat, 5),
	}
	for name, r := range bad {
		if err := Validate(r, team); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	// A time ahead of the clock is no fault of the record: a clock that stepped back makes honest
	// records read as future. Clamp bounds what the consumer sees instead.
	if err := Validate(rec("t1", item(1), testSeat, nowMS+time.Hour.Milliseconds()), team); err != nil {
		t.Errorf("a time an hour ahead: %v", err)
	}
}

func TestClampBoundsATimeAheadOfTheClockToNow(t *testing.T) {
	for name, tc := range map[string]struct {
		at      int64
		want    int64
		clamped bool
	}{
		"in the past":        {at: nowMS - 5, want: nowMS - 5},
		"now":                {at: nowMS, want: nowMS},
		"inside the allowed": {at: nowMS + MaxFutureMS, want: nowMS},
		"beyond the allowed": {at: nowMS + MaxFutureMS + 1, want: nowMS, clamped: true},
		"an hour ahead":      {at: nowMS + time.Hour.Milliseconds(), want: nowMS, clamped: true},
	} {
		got := Clamp(rec("t1", item(1), testSeat, tc.at), nowMS)
		if got.AtMS != tc.want || got.Clamped != tc.clamped {
			t.Errorf("%s: at_ms %d clamped %v, want %d and %v", name, got.AtMS, got.Clamped, tc.want, tc.clamped)
		}
	}
}

func TestAddIsOncePerItemAndSeat(t *testing.T) {
	list := put(t, nil, rec("t1", item(1), testSeat, 10))
	again, added := Add(list, Record{V: Version, Team: "t1", Seat: testSeat, Reason: ReasonNoReceipt, AtMS: 99, Item: item(1)})
	if added || len(again) != 1 || again[0].Reason != ReasonBounced || again[0].AtMS != 10 {
		t.Fatalf("a second record for the pair rewrote or added: %+v", again)
	}
	list = put(t, list, rec("t1", item(1), testSeat2, 11))
	if len(list) != 2 {
		t.Fatalf("another seat of the same item: %+v", list)
	}
}

// at_ms is the write time and never earlier than the record before it in the store.
func TestAddKeepsAtMSMonotonic(t *testing.T) {
	list := put(t, nil, rec("t1", item(1), testSeat, 100))
	list = put(t, list, rec("t1", item(2), testSeat, 40))
	if list[1].AtMS != 100 {
		t.Fatalf("the clock stepped back and the record took %d, want 100", list[1].AtMS)
	}
}

func TestAddBoundsToTheNewest256(t *testing.T) {
	var list []Record
	for i := range MaxRecords + 10 {
		list = put(t, list, rec("t1", fmt.Sprintf("$%s%03d", strings.Repeat("a", 40), i), testSeat, int64(1000+i)))
	}
	if len(list) != MaxRecords {
		t.Fatalf("%d records", len(list))
	}
	if list[0].AtMS != 1010 || list[len(list)-1].AtMS != int64(1000+MaxRecords+9) {
		t.Fatalf("kept %d..%d, want the newest", list[0].AtMS, list[len(list)-1].AtMS)
	}
}

func TestSinceIsStrictlyNewer(t *testing.T) {
	list := []Record{rec("t1", item(1), testSeat, 10), rec("t1", item(2), testSeat, 20), rec("t1", item(3), testSeat, 30)}
	got := Since(list, 20)
	if len(got) != 1 || got[0].AtMS != 30 {
		t.Fatalf("since 20 = %+v", got)
	}
}

func TestMergeDedupesByItemAndSeatAndSortsOldestFirst(t *testing.T) {
	a := []Record{rec("t1", item(1), testSeat, 30), rec("t1", item(2), testSeat, 10)}
	b := []Record{rec("t1", item(1), testSeat, 20), rec("t1", item(3), testSeat2, 15), rec("t2", item(1), testSeat, 5)}
	got := Merge(a, b)
	if len(got) != 4 {
		t.Fatalf("merged %+v", got)
	}
	for i := 1; i < len(got); i++ {
		if got[i-1].AtMS > got[i].AtMS {
			t.Fatalf("not oldest first: %+v", got)
		}
	}
	for _, r := range got {
		if r.Team == "t1" && r.Item == item(1) && r.AtMS != 20 {
			t.Fatalf("a duplicate kept the later time: %+v", r)
		}
	}
}

// The same item and seat in two teams are two failures; a merge never joins teams.
func TestMergeKeepsTeamsApart(t *testing.T) {
	got := Merge([]Record{rec("t1", item(1), testSeat, 1), rec("t2", item(1), testSeat, 2)})
	if len(got) != 2 {
		t.Fatalf("%+v", got)
	}
}
