package teamsync

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
)

// Plan 00035 Task 3.1: the fake clock's record is read by one parser. The kit prints a timer's end
// with the site that armed it, so a request deadline is told from another timer at the same due time;
// the parser reads that form only, and a line of the form before it is refused by name.

// traceEvent is one line of the fake clock's record: a timer armed, fired or cancelled, or any other
// event of the clock (an advance), which the parser passes on unread.
type traceEvent struct {
	Kind    string // "armed", "fired", "cancelled" or "other"
	Due     string // the due time as the record prints it, for the three timer kinds
	Site    string // file:line: where the timer was armed, for an arm and for the end of that timer
	Span    string // the length an arm gives, for an arm
	Reading string // the fake's own reading when the event was recorded
	Line    string // the line as the record gave it
}

// parseTrace reads the lines of the fake's record into events, oldest first, and fails by name on a
// line it cannot read: one of the form before the site was printed at the end of a timer, or one that
// starts as a timer's event and holds none of the known forms.
func parseTrace(_ []string) ([]traceEvent, error) {
	return nil, errors.New("parseTrace is not written")
}

func TestTheNewPrintedFormIsRead(t *testing.T) {
	lines := []string{
		"armed due 1h0m55s (in 45s) at client.go:425, the fake at 1h0m10s",
		"cancelled due 1h0m55s (armed at client.go:425), the fake at 1h0m52s",
		"fired due 1h0m50s (armed at verdicts.go:60), the fake at 1h0m50s",
		"advance by 5s, the fake at 1h0m55s",
	}
	want := []traceEvent{
		{Kind: "armed", Due: "1h0m55s", Site: "client.go:425", Span: "45s", Reading: "1h0m10s", Line: lines[0]},
		{Kind: "cancelled", Due: "1h0m55s", Site: "client.go:425", Reading: "1h0m52s", Line: lines[1]},
		{Kind: "fired", Due: "1h0m50s", Site: "verdicts.go:60", Reading: "1h0m50s", Line: lines[2]},
		{Kind: "other", Reading: "1h0m55s", Line: lines[3]},
	}
	got, err := parseTrace(lines)
	if err != nil {
		t.Fatalf("a record of the printed form gave %v, want its events", err)
	}
	if !slices.Equal(got, want) {
		t.Errorf("the events read are\n  %+v\nwant\n  %+v", got, want)
	}
}

func TestALineOfTheFormBeforeTheSiteWasPrintedIsRefusedByName(t *testing.T) {
	for _, line := range []string{
		"cancelled due 1h0m20s, the fake at 1h0m6s",
		"fired due 1h0m45s, the fake at 1h0m45s",
	} {
		_, err := parseTrace([]string{
			"armed due 1h0m20s (in 15s) at client.go:425, the fake at 1h0m5s", line,
		})
		if err == nil {
			t.Errorf("the line %q was read, want a refusal", line)
			continue
		}
		for _, want := range []string{"form before", line} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("the refusal of %q does not say %q: %v", line, want, err)
			}
		}
	}
}

func TestATimerLineOfNoKnownFormIsRefusedByName(t *testing.T) {
	for _, line := range []string{
		"armed due 1h0m20s",
		"armed due 1h0m20s (in 15s) at client.go:425",
		"cancelled due 1h0m20s (armed at client.go:425)",
		"fired due",
	} {
		_, err := parseTrace([]string{line})
		if err == nil || !strings.Contains(err.Error(), line) || !strings.Contains(err.Error(), "no known form") {
			t.Errorf("the line %q gave %v, want a refusal that names it and says it has no known form", line, err)
		}
	}
}

// A request deadline that was cancelled is no hazard in the printed form, as it was not before.
func TestALookReadsTheEndOfARequestDeadlineInThePrintedForm(t *testing.T) {
	armed := "armed due 1h0m55s (in 45s) at client.go:425, the fake at 1h0m10s"
	late := time.Hour + 50*time.Second
	ended := []string{armed, "cancelled due 1h0m55s (armed at client.go:425), the fake at 1h0m52s"}
	if got := deadlineAhead(ended, late, 5*time.Second); got != "" {
		t.Errorf("a request deadline cancelled in the printed form is named %q, want none", got)
	}
	fired := []string{armed, "fired due 1h0m55s (armed at client.go:425), the fake at 1h0m55s"}
	if got := deadlineAhead(fired, late, 5*time.Second); got != "" {
		t.Errorf("a request deadline fired in the printed form is named %q, want none", got)
	}
}
