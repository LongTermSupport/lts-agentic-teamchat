package alarm_test

import (
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/alarm"
)

const silence = 15 * time.Minute

type fixture struct {
	clock time.Duration
	tr    *alarm.Tracker
}

func newFixture(start time.Duration) *fixture {
	f := &fixture{clock: start}
	f.tr = alarm.New(silence, func() time.Duration { return f.clock })
	return f
}

func (f *fixture) advance(d time.Duration) { f.clock += d }

func TestFourteenMinutesNoReportFifteenOne(t *testing.T) {
	f := newFixture(time.Hour)
	f.tr.Delivered("a")
	f.advance(14 * time.Minute)
	if _, ok := f.tr.Take(true); ok {
		t.Fatal("reported at 14m")
	}
	f.advance(time.Minute)
	r, ok := f.tr.Take(true)
	if !ok {
		t.Fatal("no report at exactly 15m")
	}
	if r.SilentFor != silence {
		t.Fatalf("SilentFor = %v", r.SilentFor)
	}
	if _, again := f.tr.Take(true); again {
		t.Fatal("second Take reported again")
	}
}

func TestSignOfLifeEndsEpisodeAndLaterOwedReportsAgain(t *testing.T) {
	signs := map[string]func(f *fixture){
		"hook":   func(f *fixture) { f.tr.HookAccepted() },
		"proven": func(f *fixture) { f.tr.Proven("a") },
	}
	for name, sign := range signs {
		t.Run(name, func(t *testing.T) {
			f := newFixture(0)
			f.tr.Delivered("a")
			f.advance(silence)
			if _, ok := f.tr.Take(true); !ok {
				t.Fatal("first episode not reported")
			}
			sign(f)
			f.tr.Delivered("b")
			if _, ok := f.tr.Take(true); ok {
				t.Fatal("reported right after sign of life")
			}
			f.advance(silence - time.Second)
			if _, ok := f.tr.Take(true); ok {
				t.Fatal("reported before another 15m")
			}
			f.advance(time.Second)
			if _, ok := f.tr.Take(true); !ok {
				t.Fatal("second episode not reported")
			}
		})
	}
}

func TestFortyDeliveriesOneReport(t *testing.T) {
	f := newFixture(0)
	for i := range 40 {
		f.tr.Delivered(string(rune('A' + i)))
		f.advance(time.Second)
	}
	f.advance(silence)
	r, ok := f.tr.Take(true)
	if !ok {
		t.Fatal("no report")
	}
	if r.OldestID != "A" || r.Unproven != 40 || r.Reason != alarm.ReasonUnacknowledged {
		t.Fatalf("report = %+v", r)
	}
	if _, again := f.tr.Take(true); again {
		t.Fatal("second report")
	}
}

func TestDeliveredTwiceCountsOnce(t *testing.T) {
	f := newFixture(0)
	f.tr.Delivered("a")
	f.tr.Delivered("a")
	f.advance(silence)
	r, ok := f.tr.Take(true)
	if !ok || r.Unproven != 1 {
		t.Fatalf("report = %+v ok=%v", r, ok)
	}
}

func TestOldestAdvancesWhenOldestProven(t *testing.T) {
	f := newFixture(0)
	f.tr.Delivered("a")
	f.tr.Delivered("b")
	f.tr.Proven("a")
	f.advance(silence)
	r, ok := f.tr.Take(true)
	if !ok || r.OldestID != "b" || r.Unproven != 1 {
		t.Fatalf("report = %+v ok=%v", r, ok)
	}
}

func TestAllProvenNothingOwed(t *testing.T) {
	f := newFixture(0)
	f.tr.Delivered("a")
	f.tr.Delivered("b")
	f.tr.Proven("a")
	f.tr.Proven("b")
	f.advance(10 * silence)
	if _, ok := f.tr.Take(true); ok {
		t.Fatal("reported with nothing owed")
	}
	if _, ok := f.tr.NextDue(); ok {
		t.Fatal("NextDue with nothing owed")
	}
}

func TestRefusalsOnly(t *testing.T) {
	f := newFixture(0)
	f.tr.HookRefused("stale")
	f.tr.HookRefused("stale")
	f.advance(silence - time.Minute)
	f.tr.HookRefused("auth")
	f.advance(time.Minute)
	r, ok := f.tr.Take(true)
	if !ok {
		t.Fatal("no report")
	}
	if r.Reason != alarm.ReasonHooksRefused || r.OldestID != "" || r.Unproven != 0 {
		t.Fatalf("report = %+v", r)
	}
	if r.Refusals["stale"] != 2 || r.Refusals["auth"] != 1 || len(r.Refusals) != 2 {
		t.Fatalf("refusals = %v", r.Refusals)
	}
	r.Refusals["stale"] = 99
	f.tr.HookAccepted()
	f.tr.HookRefused("stale")
	f.advance(silence - time.Minute)
	f.tr.HookRefused("stale")
	f.advance(time.Minute)
	r2, ok := f.tr.Take(true)
	if !ok || r2.Refusals["stale"] != 2 {
		t.Fatalf("refusals not a copy or not reset: %+v ok=%v", r2, ok)
	}
}

func TestRefusalsWithDeliveryIsUnacknowledged(t *testing.T) {
	f := newFixture(0)
	f.tr.HookRefused("stale")
	f.tr.Delivered("a")
	f.advance(silence)
	r, ok := f.tr.Take(true)
	if !ok || r.Reason != alarm.ReasonUnacknowledged || r.Refusals["stale"] != 1 {
		t.Fatalf("report = %+v ok=%v", r, ok)
	}
}

func TestAcceptedHookClearsRefusals(t *testing.T) {
	f := newFixture(0)
	f.tr.HookRefused("stale")
	f.tr.HookAccepted()
	f.advance(10 * silence)
	if _, ok := f.tr.Take(true); ok {
		t.Fatal("reported after accepted hook cleared refusals")
	}
	if _, ok := f.tr.NextDue(); ok {
		t.Fatal("NextDue after refusals cleared")
	}
}

func TestTranscriptGrewDoesNotResetSilence(t *testing.T) {
	f := newFixture(0)
	f.tr.Delivered("a")
	f.advance(10 * time.Minute)
	f.tr.TranscriptGrew()
	f.advance(5 * time.Minute)
	r, ok := f.tr.Take(true)
	if !ok {
		t.Fatal("transcript growth reset the silence clock")
	}
	if r.TranscriptGrewAgo != 5*time.Minute {
		t.Fatalf("TranscriptGrewAgo = %v", r.TranscriptGrewAgo)
	}
}

func TestTranscriptGrewNeverClearsReportedEpisode(t *testing.T) {
	f := newFixture(0)
	f.tr.Delivered("a")
	f.advance(silence)
	if _, ok := f.tr.Take(true); !ok {
		t.Fatal("no report")
	}
	f.tr.TranscriptGrew()
	f.advance(10 * silence)
	f.tr.TranscriptGrew()
	if _, ok := f.tr.Take(true); ok {
		t.Fatal("transcript growth cleared the reported mark")
	}
	if _, ok := f.tr.NextDue(); ok {
		t.Fatal("NextDue after reported episode and growth")
	}
}

func TestRealCaseRefusingProcessKeepsWritingTranscript(t *testing.T) {
	f := newFixture(0)
	f.tr.HookAccepted()
	f.tr.Delivered("a")
	reports := 0
	var last alarm.Report
	for range 15 {
		f.advance(time.Minute)
		f.tr.HookRefused("stale")
		f.tr.TranscriptGrew()
		if r, ok := f.tr.Take(true); ok {
			reports++
			last = r
		}
	}
	if reports != 1 {
		t.Fatalf("reports = %d", reports)
	}
	if last.Reason != alarm.ReasonUnacknowledged || last.OldestID != "a" {
		t.Fatalf("report = %+v", last)
	}
	if last.TranscriptGrewAgo != 0 || last.LastHookAgo != silence {
		t.Fatalf("ago = %v, %v", last.TranscriptGrewAgo, last.LastHookAgo)
	}
	if last.Refusals["stale"] != 15 {
		t.Fatalf("refusals = %v", last.Refusals)
	}
	for range 5 {
		f.advance(time.Minute)
		f.tr.TranscriptGrew()
		if _, ok := f.tr.Take(true); ok {
			t.Fatal("second report in the same episode")
		}
	}
}

func TestAgoNeverIsMinusOneAndHookAgo(t *testing.T) {
	f := newFixture(0)
	f.tr.Delivered("a")
	f.advance(silence)
	r, ok := f.tr.Take(true)
	if !ok || r.TranscriptGrewAgo != -1 || r.LastHookAgo != -1 {
		t.Fatalf("report = %+v ok=%v", r, ok)
	}
	f.tr.HookAccepted()
	f.advance(3 * time.Minute)
	f.tr.Delivered("b")
	f.advance(silence)
	r, ok = f.tr.Take(true)
	if !ok {
		t.Fatal("no report")
	}
	if r.LastHookAgo != 3*time.Minute+silence {
		t.Fatalf("LastHookAgo = %v", r.LastHookAgo)
	}
}

func TestNextDue(t *testing.T) {
	f := newFixture(time.Hour)
	if _, ok := f.tr.NextDue(); ok {
		t.Fatal("NextDue on a fresh tracker")
	}
	f.advance(2 * time.Minute)
	f.tr.Delivered("a")
	due, ok := f.tr.NextDue()
	if !ok || due != time.Hour+2*time.Minute+silence {
		t.Fatalf("due = %v ok=%v", due, ok)
	}
	f.advance(5 * time.Minute)
	f.tr.HookAccepted()
	due, ok = f.tr.NextDue()
	if !ok || due != time.Hour+7*time.Minute+silence {
		t.Fatalf("due after life = %v ok=%v", due, ok)
	}
	f.advance(silence)
	if _, taken := f.tr.Take(true); !taken {
		t.Fatal("not due at NextDue")
	}
	if _, again := f.tr.NextDue(); again {
		t.Fatal("NextDue after the episode is reported")
	}
}

func TestNextDueIsFirstTakeInstant(t *testing.T) {
	f := newFixture(5 * time.Minute)
	f.tr.HookRefused("x")
	due, ok := f.tr.NextDue()
	if !ok {
		t.Fatal("no NextDue")
	}
	f.clock = due - time.Nanosecond
	f.tr.HookRefused("x")
	if _, early := f.tr.Take(true); early {
		t.Fatal("Take true before NextDue")
	}
	f.clock = due
	if _, onTime := f.tr.Take(true); !onTime {
		t.Fatal("Take false at NextDue")
	}
}

func TestNotLiveNeverReportsNorMarks(t *testing.T) {
	f := newFixture(0)
	f.tr.Delivered("a")
	f.advance(2 * silence)
	if _, ok := f.tr.Take(false); ok {
		t.Fatal("reported while not live")
	}
	if _, ok := f.tr.NextDue(); !ok {
		t.Fatal("not-live Take marked the episode reported")
	}
	if _, ok := f.tr.Take(true); !ok {
		t.Fatal("no report once live")
	}
}

func TestFreshTrackerAtHugeClockDeliveryNotOld(t *testing.T) {
	f := newFixture(1000 * time.Hour)
	f.tr.Delivered("a")
	if _, ok := f.tr.Take(true); ok {
		t.Fatal("fresh delivery looked old")
	}
	f.advance(silence - time.Nanosecond)
	if _, ok := f.tr.Take(true); ok {
		t.Fatal("due before +15m")
	}
	f.advance(time.Nanosecond)
	if _, ok := f.tr.Take(true); !ok {
		t.Fatal("not due at +15m")
	}
}

func TestOwedSinceStartsOnlyWhenOwedFree(t *testing.T) {
	f := newFixture(0)
	f.advance(20 * time.Minute)
	f.tr.Delivered("a")
	f.advance(10 * time.Minute)
	f.tr.Delivered("b")
	if _, ok := f.tr.Take(true); ok {
		t.Fatal("second delivery restarted or aged the clock wrongly")
	}
	f.advance(5 * time.Minute)
	if _, ok := f.tr.Take(true); !ok {
		t.Fatal("not due 15m after the first delivery")
	}
}

func TestProvenUnknownIDIsHarmless(t *testing.T) {
	f := newFixture(0)
	f.tr.Proven("nope")
	f.tr.Delivered("a")
	f.tr.Proven("nope")
	f.advance(silence)
	r, ok := f.tr.Take(true)
	if !ok || r.Unproven != 1 || r.OldestID != "a" {
		t.Fatalf("report = %+v ok=%v", r, ok)
	}
}

func TestSilenceUsesLaterOfLifeAndOwed(t *testing.T) {
	f := newFixture(0)
	f.advance(time.Minute)
	f.tr.HookAccepted()
	f.advance(time.Minute)
	f.tr.Delivered("a")
	f.advance(silence)
	r, ok := f.tr.Take(true)
	if !ok || r.SilentFor != silence {
		t.Fatalf("report = %+v ok=%v", r, ok)
	}
}

// Forget drops an owed delivery the engine stopped watching, without a sign of life: the episode
// neither restarts nor clears, and nothing left owed means nothing to report.
func TestForgetDropsAnOwedDeliveryWithoutASignOfLife(t *testing.T) {
	f := newFixture(0)
	f.tr.Delivered("a")
	f.tr.Delivered("b")
	f.advance(10 * time.Minute)
	f.tr.Forget("a")
	f.advance(5 * time.Minute)
	r, ok := f.tr.Take(true)
	if !ok || r.Unproven != 1 || r.OldestID != "b" || r.SilentFor != silence {
		t.Fatalf("report = %+v ok=%v", r, ok)
	}
	f.tr.Forget("b")
	f.tr.Forget("nope")
	if _, due := f.tr.NextDue(); due {
		t.Fatal("nothing owed, yet a due time")
	}
}

// A single stray refusal on an idle seat is no episode: 15 quiet minutes later nothing is reported
// and nothing is due. Refusals owe only while they keep arriving: the latest is less than the
// window old at the report time, and no hook was accepted after it.
func TestAStrayRefusalOnAnIdleSeatReportsNothing(t *testing.T) {
	f := newFixture(0)
	f.tr.HookAccepted()
	f.advance(time.Minute)
	f.tr.HookRefused("chain")
	f.advance(silence)
	if r, ok := f.tr.Take(true); ok {
		t.Fatalf("a stray refusal reported: %+v", r)
	}
	if _, ok := f.tr.NextDue(); ok {
		t.Fatal("a stray refusal left a due time")
	}
}

// The real case without a delivery: refusals keep arriving, so 15 minutes after the first the seat
// is reported, once.
func TestRefusalsKeepingArrivingReportAtTheWindow(t *testing.T) {
	f := newFixture(0)
	f.tr.HookAccepted()
	f.advance(time.Minute)
	for range 5 {
		f.tr.HookRefused("chain")
		f.advance(3 * time.Minute)
	}
	r, ok := f.tr.Take(true)
	if !ok || r.Reason != alarm.ReasonHooksRefused || r.Refusals["chain"] != 5 {
		t.Fatalf("report %+v ok=%v", r, ok)
	}
	if _, again := f.tr.Take(true); again {
		t.Fatal("reported twice")
	}
}

// A refusal after a gap of more than the window starts the count again: the old strays are no part
// of the episode and its clock starts at the new refusal.
func TestARefusalAfterALongGapRestartsTheEpisode(t *testing.T) {
	f := newFixture(0)
	f.tr.HookRefused("socket")
	f.advance(silence + time.Minute)
	f.tr.HookRefused("chain")
	f.advance(silence - time.Minute)
	f.tr.HookRefused("chain")
	f.advance(time.Minute)
	r, ok := f.tr.Take(true)
	if !ok || r.SilentFor != silence || r.Refusals["socket"] != 0 || r.Refusals["chain"] != 2 {
		t.Fatalf("report %+v ok=%v", r, ok)
	}
}

// A tool hook is neither a sign of life nor a refusal: it does not end an episode or restart the
// silence, and the report carries its age.
func TestAToolHookIsNotASignOfLifeAndIsReported(t *testing.T) {
	f := newFixture(0)
	f.tr.Delivered("a")
	f.advance(10 * time.Minute)
	f.tr.ToolHook()
	f.advance(5 * time.Minute)
	r, ok := f.tr.Take(true)
	if !ok || r.ToolHookAgo != 5*time.Minute || r.SilentFor != silence {
		t.Fatalf("report %+v ok=%v", r, ok)
	}
	f.tr.ToolHook()
	f.advance(silence)
	if _, again := f.tr.Take(true); again {
		t.Fatal("a tool hook ended the reported episode")
	}
	g := newFixture(0)
	g.tr.Delivered("a")
	g.advance(silence)
	if r, ok := g.tr.Take(true); !ok || r.ToolHookAgo != -1 {
		t.Fatalf("no tool hook: %+v ok=%v", r, ok)
	}
	h := newFixture(0)
	h.tr.ToolHook()
	h.advance(10 * silence)
	if _, ok := h.tr.Take(true); ok {
		t.Fatal("a tool hook alone owed something")
	}
}
