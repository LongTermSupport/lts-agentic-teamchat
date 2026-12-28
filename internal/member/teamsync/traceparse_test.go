package teamsync

import (
	"context"
	"fmt"
	"slices"
	"strconv"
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
func parseTrace(lines []string) ([]traceEvent, error) {
	events := make([]traceEvent, 0, len(lines))
	for _, line := range lines {
		ev, err := parseTraceLine(line)
		if err != nil {
			return nil, err
		}
		events = append(events, ev)
	}
	return events, nil
}

const (
	kindArmed     = "armed"
	kindFired     = "fired"
	kindCancelled = "cancelled"
	kindOther     = "other"
)

// parseTraceLine reads one line of the record.
func parseTraceLine(line string) (traceEvent, error) {
	for _, kind := range []string{kindArmed, kindFired, kindCancelled} {
		rest, ok := strings.CutPrefix(line, kind+" due")
		if !ok || (rest != "" && rest[0] != ' ') {
			continue
		}
		return parseTimerLine(kind, strings.TrimPrefix(rest, " "), line)
	}
	return parseOtherLine(line)
}

// parseOtherLine reads the three lines of the kit that are not a timer's event (clock/fake.go of the
// kit, event.String: advance at line 382, suspend at 384, wall step at 388) and refuses any other.
func parseOtherLine(line string) (traceEvent, error) {
	reading, ok := otherReading(line)
	if !ok {
		return traceEvent{}, fmt.Errorf("the record line %q has no known form", line)
	}
	return traceEvent{Kind: kindOther, Reading: reading, Line: line}, nil
}

// otherReading is the reading an advance, a suspend or a wall step line carries, false for a line
// that is none of the three.
func otherReading(line string) (string, bool) {
	if rest, ok := strings.CutPrefix(line, "advance by "); ok {
		by, reading, ok := strings.Cut(rest, " from ")
		return reading, ok && by != "" && reading != ""
	}
	if rest, ok := strings.CutPrefix(line, "suspend by "); ok {
		by, reading, ok := strings.Cut(rest, ", the fake at ")
		return reading, ok && by != "" && reading != ""
	}
	if rest, ok := strings.CutPrefix(line, "wall step by "); ok {
		ms, reading, ok := strings.Cut(rest, "ms, the fake at ")
		_, err := strconv.Atoi(ms)
		return reading, ok && err == nil && reading != ""
	}
	return "", false
}

// parseTimerLine reads the part of a timer line after "<kind> due ".
func parseTimerLine(kind, rest, line string) (traceEvent, error) {
	noForm := fmt.Errorf("the record line %q has no known form", line)
	head, reading, ok := strings.Cut(rest, ", the fake at ")
	if !ok || head == "" || reading == "" {
		return traceEvent{}, noForm
	}
	ev := traceEvent{Kind: kind, Reading: reading, Line: line}
	if kind == kindArmed {
		due, tail, ok := strings.Cut(head, " (in ")
		span, site, ok2 := strings.Cut(tail, ") at ")
		if !ok || !ok2 || due == "" || span == "" || site == "" {
			return traceEvent{}, noForm
		}
		ev.Due, ev.Span, ev.Site = due, span, site
		return ev, nil
	}
	if !strings.Contains(head, " ") {
		return traceEvent{}, fmt.Errorf("the record line %q is of the form before a timer's end named the "+
			"site that armed it; the kit prints that site now and this parser reads that form only", line)
	}
	due, tail, ok := strings.Cut(head, " (armed at ")
	site, closed := strings.CutSuffix(tail, ")")
	if !ok || !closed || due == "" || site == "" {
		return traceEvent{}, noForm
	}
	ev.Due, ev.Site = due, site
	return ev, nil
}

func TestTheNewPrintedFormIsRead(t *testing.T) {
	lines := []string{
		"armed due 1h0m55s (in 45s) at client.go:425, the fake at 1h0m10s",
		"cancelled due 1h0m55s (armed at client.go:425), the fake at 1h0m52s",
		"fired due 1h0m50s (armed at verdicts.go:60), the fake at 1h0m50s",
		"advance by 5s from 1h0m55s",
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
	if got, err := deadlineAhead(ended, late, 5*time.Second); err != nil || got != "" {
		t.Errorf("a request deadline cancelled in the printed form gave %q, %v, want none", got, err)
	}
	fired := []string{armed, "fired due 1h0m55s (armed at client.go:425), the fake at 1h0m55s"}
	if got, err := deadlineAhead(fired, late, 5*time.Second); err != nil || got != "" {
		t.Errorf("a request deadline fired in the printed form gave %q, %v, want none", got, err)
	}
}

// A record with a line of the form before is no record without a deadline: the look's wait fails by
// name, and says how many requests were in flight.
func TestARecordOfTheFormBeforeFailsTheLooksWaitByName(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), heldBound)
	defer cancel()
	record := func() []string {
		return []string{heldSync, "cancelled due 1h0m55s, the fake at 1h0m52s"}
	}
	now := func() time.Duration { return heldNow }
	held := func() int { return 1 }
	err := waitRequestsClear(ctx, time.Millisecond, record, now, held, heldLook)
	if err == nil {
		t.Fatal("a record of the form before gave no failure")
	}
	for _, want := range []string{"cannot be read", "1 request", "form before", "cancelled due 1h0m55s, the fake at 1h0m52s"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the failure does not say %q: %v", want, err)
		}
	}
}
