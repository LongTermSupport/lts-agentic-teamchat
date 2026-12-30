package teamsync

import (
	"strings"
	"testing"
	"time"
)

// Plan 00035 Task 3.1, the pairing unit: a look names a request deadline by the arming site of each
// timer. A timer armed at a client site and not ended is a request deadline, counted per site and
// due as armed minus ended. The verdict loop's timer is never one, though it shares a due with a
// request's limit. An end whose arm is not in the record is refused by name.

const (
	pairHeld     = "armed due 1h0m45s (in 45s) at client.go:425, the fake at 1h0m0s"
	pairArm15    = "armed due 1h0m15s (in 15s) at client.go:425, the fake at 1h0m0s"
	pairEnd15    = "cancelled due 1h0m15s (armed at client.go:425), the fake at 1h0m0s"
	pairVerdict  = "armed due 1h0m15s (in 5s) at verdicts.go:60, the fake at 1h0m10s"
	pairLookAt   = time.Hour + 10*time.Second
	pairLookStep = 5 * time.Second
)

// The failing record of the no-reading test, reduced to its shape: the held sync is armed for a
// later due, the client's own pairs at the due of the look are balanced, and one arm of the verdict
// loop shares that due with no end. No request deadline is in reach of the look, so none is named.
func TestABalancedClientPairBesideAVerdictTimerAtOneDueNamesNoDeadline(t *testing.T) {
	trace := []string{pairHeld, pairArm15, pairEnd15, pairArm15, pairEnd15, pairVerdict}
	got, err := deadlineAhead(trace, pairLookAt, pairLookStep)
	if err != nil || got != "" {
		t.Errorf("a record with balanced client pairs and a verdict timer at one due gave %q, %v, want none", got, err)
	}
}

// Two requests from one site at one due are two deadlines, and one end leaves one.
func TestTwoRequestsAtOneSiteAndDueAreCountedByTheirEnds(t *testing.T) {
	cases := []struct {
		name  string
		trace []string
		want  string
	}{
		{"two armed, none ended", []string{pairArm15, pairArm15}, "1h0m15s"},
		{"two armed, one ended", []string{pairArm15, pairArm15, pairEnd15}, "1h0m15s"},
		{"two armed, both ended", []string{pairArm15, pairArm15, pairEnd15, pairEnd15}, ""},
	}
	for _, c := range cases {
		got, err := deadlineAhead(c.trace, pairLookAt, pairLookStep)
		if err != nil || got != c.want {
			t.Errorf("%s: gave %q, %v, want %q", c.name, got, err, c.want)
		}
	}
}

// A cancel or a fire whose arm is not in the record is refused by name, never counted as zero: the
// fake keeps the last events only, and an end whose arm fell out of them could hide a deadline.
func TestAnEndWhoseArmIsNotInTheRecordIsRefusedByName(t *testing.T) {
	cases := []struct {
		name  string
		trace []string
		line  string
	}{
		{
			"a cancel with no arm",
			[]string{pairHeld, "cancelled due 1h0m20s (armed at client.go:425), the fake at 1h0m6s"},
			"cancelled due 1h0m20s (armed at client.go:425), the fake at 1h0m6s",
		},
		{
			"a fire with no arm, as the first event of the record",
			[]string{"fired due 1h0m5s (armed at verdicts.go:60), the fake at 1h0m5s", pairHeld},
			"fired due 1h0m5s (armed at verdicts.go:60), the fake at 1h0m5s",
		},
		{
			"an end at the site of another arm at the same due",
			[]string{pairVerdict, pairEnd15},
			pairEnd15,
		},
	}
	for _, c := range cases {
		_, err := deadlineAhead(c.trace, pairLookAt, pairLookStep)
		if err == nil {
			t.Errorf("%s: no refusal", c.name)
			continue
		}
		for _, want := range []string{"arm is not in the record", c.line} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("%s: the refusal does not say %q: %v", c.name, want, err)
			}
		}
	}
}
