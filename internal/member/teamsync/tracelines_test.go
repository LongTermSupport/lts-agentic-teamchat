package teamsync

import (
	"strings"
	"testing"
)

// Plan 00035 Task 3.1: the record is read by its known lines only. The kit prints six forms
// (clock/fake.go of the pinned kit, in event.String): an arm (line 376), a cancel (378), a fire
// (380), an advance (382), a suspend (384) and a wall step (388). A line of any other form is
// refused by name: a kit that renames a verb must turn the tests red, never be read as an
// advance.

// The three lines that are not a timer's event are read with the reading they carry. The advance
// carries its reading after "from", the other two after "the fake at".
func TestTheKitsOtherLinesAreRead(t *testing.T) {
	cases := []struct{ line, reading string }{
		{"advance by 5s from 1h0m50s", "1h0m50s"},
		{"suspend by 3s, the fake at 1h0m55s", "1h0m55s"},
		{"wall step by 250ms, the fake at 1h1m0s", "1h1m0s"},
	}
	for _, c := range cases {
		got, err := parseTrace([]string{c.line})
		if err != nil || len(got) != 1 {
			t.Errorf("the kit's line %q gave %v, %v, want one event", c.line, got, err)
			continue
		}
		if got[0].Kind != kindOther || got[0].Reading != c.reading || got[0].Line != c.line {
			t.Errorf("the kit's line %q is read as %+v, want kind %q and reading %q", c.line, got[0], kindOther, c.reading)
		}
	}
}

func TestALineOfNoKnownFormIsRefusedByName(t *testing.T) {
	for _, line := range []string{
		"stepped by 5s, the fake at 1h0m0s",
		"advance by 5s, the fake at 1h0m5s",
		"armed-due 1h0m15s (in 15s) at client.go:425, the fake at 1h0m0s",
		"wall step by soon, the fake at 1h0m0s",
		"",
	} {
		_, err := parseTrace([]string{line})
		if err == nil || !strings.Contains(err.Error(), "no known form") || !strings.Contains(err.Error(), line) {
			t.Errorf("the line %q gave %v, want a refusal that names it and says it has no known form", line, err)
		}
	}
}

// realRecord is the record a failed look of the verdict loop printed on the forge, as the kit
// printed it: every line is read, none is refused, so the refusal of unknown lines does not trip
// on a line the kit really prints.
var realRecord = strings.Split(strings.TrimSpace(`
armed due 1h0m15s (in 15s) at client.go:425, the fake at 1h0m0s
cancelled due 1h0m15s (armed at client.go:425), the fake at 1h0m0s
armed due 1h0m15s (in 15s) at client.go:425, the fake at 1h0m0s
cancelled due 1h0m15s (armed at client.go:425), the fake at 1h0m0s
armed due 1h0m15s (in 15s) at client.go:425, the fake at 1h0m0s
cancelled due 1h0m15s (armed at client.go:425), the fake at 1h0m0s
armed due 1h0m15s (in 15s) at client.go:425, the fake at 1h0m0s
cancelled due 1h0m15s (armed at client.go:425), the fake at 1h0m0s
armed due 1h0m15s (in 15s) at client.go:425, the fake at 1h0m0s
cancelled due 1h0m15s (armed at client.go:425), the fake at 1h0m0s
armed due 1h0m15s (in 15s) at client.go:425, the fake at 1h0m0s
cancelled due 1h0m15s (armed at client.go:425), the fake at 1h0m0s
armed due 1h0m5s (in 5s) at verdicts.go:60, the fake at 1h0m0s
armed due 1h0m30s (in 30s) at siderooms.go:262, the fake at 1h0m0s
armed due 1h0m1s (in 1s) at announce.go:43, the fake at 1h0m0s
armed due 1h0m30s (in 30s) at siderooms.go:262, the fake at 1h0m0s
armed due 1h0m15s (in 15s) at client.go:425, the fake at 1h0m0s
armed due 1h0m15s (in 15s) at client.go:425, the fake at 1h0m0s
armed due 1h0m45s (in 45s) at client.go:425, the fake at 1h0m0s
armed due 1h0m30s (in 30s) at sync.go:104, the fake at 1h0m0s
cancelled due 1h0m15s (armed at client.go:425), the fake at 1h0m0s
cancelled due 1h0m30s (armed at siderooms.go:262), the fake at 1h0m0s
cancelled due 1h0m1s (armed at announce.go:43), the fake at 1h0m0s
armed due 1h0m2s (in 2s) at announce.go:43, the fake at 1h0m0s
cancelled due 1h0m5s (armed at verdicts.go:60), the fake at 1h0m0s
armed due 1h0m5s (in 5s) at verdicts.go:60, the fake at 1h0m0s
cancelled due 1h0m15s (armed at client.go:425), the fake at 1h0m0s
cancelled due 1h0m30s (armed at siderooms.go:262), the fake at 1h0m0s
cancelled due 1h0m5s (armed at verdicts.go:60), the fake at 1h0m0s
cancelled due 1h0m2s (armed at announce.go:43), the fake at 1h0m0s
armed due 1h0m5s (in 5s) at verdicts.go:60, the fake at 1h0m0s
armed due 1h0m15s (in 15s) at client.go:425, the fake at 1h0m0s
advance by 5s from 1h0m0s
fired due 1h0m5s (armed at verdicts.go:60), the fake at 1h0m5s
armed due 1h0m10s (in 5s) at verdicts.go:60, the fake at 1h0m5s
advance by 5s from 1h0m5s
fired due 1h0m10s (armed at verdicts.go:60), the fake at 1h0m10s
armed due 1h0m15s (in 5s) at verdicts.go:60, the fake at 1h0m10s
cancelled due 1h0m15s (armed at client.go:425), the fake at 1h0m10s
armed due 1h10m10s (in 10m0s) at announce.go:43, the fake at 1h0m10s
`), "\n")

func TestTheRealRecordOfAFailedLookIsRead(t *testing.T) {
	if len(realRecord) != 40 {
		t.Fatalf("the fixture holds %d lines, want the 40 the failed look printed", len(realRecord))
	}
	got, err := parseTrace(realRecord)
	if err != nil {
		t.Fatalf("the record the kit printed was refused: %v", err)
	}
	if len(got) != len(realRecord) {
		t.Errorf("%d events were read from %d lines", len(got), len(realRecord))
	}
}
