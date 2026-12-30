package keeper

import (
	"os"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/term"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/wire"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

var floorLaunch = []string{"--claude", "--kind", "host", "--role", "worker", "--floor", "opus-5.5", "--floor-effort", "high", "--", "claude"}

// verdictNow is the run's verdict.json, and whether it is there.
func (w *world) verdictNow() (state.Verdict, bool) {
	data, err := os.ReadFile(w.runDir().Verdict())
	if err != nil {
		return state.Verdict{}, false
	}
	v, err := state.DecodeVerdict(data)
	mustDo(w.t, err)
	return v, true
}

// observe puts what the status line would have recorded in the run.
func (w *world) observe(doc string) {
	w.t.Helper()
	mustDo(w.t, os.WriteFile(w.runDir().Observed(), []byte(doc), 0o600))
}

// awaitVerdict is the verdict the run comes to hold in the state want.
func (w *world) awaitVerdict(want string) state.Verdict {
	w.t.Helper()
	var got state.Verdict
	w.eventually("a "+want+" verdict", func() bool {
		v, ok := w.verdictNow()
		got = v
		return ok && v.State == want
	})
	return got
}

// Plan 00003 Task 3.2: a run under a floor is unverified until the status line reports, then ok
// or below by what it reports; the verdict is rewritten only when it changes.
func TestTheKeeperJudgesTheSessionAgainstItsFloor(t *testing.T) {
	w := newWorld(t, floorLaunch...)
	l, c, res := w.running(0)
	if v := w.awaitVerdict("unverified"); v.Model != nil || v.Effort != nil {
		t.Fatalf("an unobserved session's verdict %+v", v)
	}
	w.observe(`{"v":1,"model":"claude-opus-5-5","effort":"high","at_ms":1}`)
	w.advance(floorPoll)
	ok := w.awaitVerdict("ok")
	if ok.Model == nil || *ok.Model != "claude-opus-5-5" {
		t.Fatalf("ok verdict %+v", ok)
	}
	w.advance(floorPoll)
	w.eventually("an unchanged verdict left as it was", func() bool {
		v, there := w.verdictNow()
		return there && v.AtMS == ok.AtMS
	})
	w.observe(`{"v":1,"model":"claude-sonnet-5-5","effort":"high","at_ms":2}`)
	w.advance(floorPoll)
	if below := w.awaitVerdict("below"); below.Model == nil || *below.Model != "claude-sonnet-5-5" {
		t.Fatalf("below verdict %+v", below)
	}
	w.observe(`{"v":1,"model":"claude-opus-5-5","effort":null,"at_ms":3}`)
	w.advance(floorPoll)
	w.eventually("an effort not reported is below", func() bool {
		v, there := w.verdictNow()
		return there && v.State == "below" && v.Model != nil && *v.Model == "claude-opus-5-5"
	})
	c.code(0)
	l.expect(t, wire.KindEnd)
	l.code(0)
	exitOf(t, res, term.ExitOK)
}

// polls is n polls of the floor watch, one after the other on the fake clock.
func (w *world) polls(n int) {
	w.t.Helper()
	for range n {
		w.advance(floorPoll)
	}
}

// Plan 00003 Task 3.3 unit 3b: the keeper rewrites an unchanged verdict once an announce period has
// passed since it was judged, so the link can tell a keeper that is judging from one that stopped; not
// before the period, so a steady verdict is not written every poll; and a changed one at once.
func TestAnUnchangedVerdictIsRewrittenOnlyOncePerAnnouncePeriod(t *testing.T) {
	w := newWorld(t, floorLaunch...)
	l, c, res := w.running(0)
	w.awaitVerdict("unverified")
	w.observe(`{"v":1,"model":"claude-opus-5-5","effort":"high","at_ms":1}`)
	w.advance(floorPoll)
	ok := w.awaitVerdict("ok")
	w.polls(int(proto.KitAnnouncePeriod/floorPoll) - 1)
	w.eventually("an unchanged verdict not yet a period old is left as it was", func() bool {
		v, there := w.verdictNow()
		return there && v.State == "ok" && v.AtMS == ok.AtMS
	})
	w.advance(floorPoll)
	w.eventually("an unchanged verdict a period old is rewritten with the time it was judged", func() bool {
		v, there := w.verdictNow()
		return there && v.State == "ok" && v.AtMS >= ok.AtMS+proto.KitAnnouncePeriod.Milliseconds()
	})
	w.observe(`{"v":1,"model":"claude-sonnet-5-5","effort":"high","at_ms":2}`)
	w.advance(floorPoll)
	w.awaitVerdict("below")
	c.code(0)
	l.expect(t, wire.KindEnd)
	l.code(0)
	exitOf(t, res, term.ExitOK)
}

// The heartbeat is taken only from a poll whose evaluation succeeded: a keeper whose observation does
// not read must not keep stamping a verdict it could not judge.
func TestAFailedEvaluationDoesNotRefreshTheVerdict(t *testing.T) {
	w := newWorld(t, floorLaunch...)
	l, c, res := w.running(0)
	first := w.awaitVerdict("unverified")
	w.observe(`{"v":1,"SECRET":1}`)
	w.polls(int(proto.KitAnnouncePeriod/floorPoll) + 1)
	w.logged("the observation could not be read")
	w.eventually("a verdict judged on an observation that does not read is not refreshed", func() bool {
		v, there := w.verdictNow()
		return there && v.State == "unverified" && v.AtMS == first.AtMS
	})
	c.code(0)
	l.expect(t, wire.KindEnd)
	l.code(0)
	exitOf(t, res, term.ExitOK)
}

// An observation that stops reading is not a reading: a verdict that stands, ok or below, is left as
// it is, with the stamp it had, so it ages out to stale at the link and the team is told, and a
// below is never released as a recovery by a read that failed.
func TestAStandingVerdictIsLeftAloneWhenTheObservationStopsReading(t *testing.T) {
	for name, observation := range map[string]string{
		"ok":    `{"v":1,"model":"claude-opus-5-5","effort":"high","at_ms":1}`,
		"below": `{"v":1,"model":"claude-sonnet-5-5","effort":"high","at_ms":2}`,
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t, floorLaunch...)
			l, c, res := w.running(0)
			w.awaitVerdict("unverified")
			w.observe(observation)
			w.advance(floorPoll)
			standing := w.awaitVerdict(name)
			w.observe(`{"v":1,"SECRET":1}`)
			w.polls(3)
			w.logged("the observation could not be read")
			w.eventually("a verdict that stands is left as it is", func() bool {
				v, there := w.verdictNow()
				return there && v.State == name && v.AtMS == standing.AtMS
			})
			c.code(0)
			l.expect(t, wire.KindEnd)
			l.code(0)
			exitOf(t, res, term.ExitOK)
		})
	}
}

// A launch whose observation does not read from its very first poll has no verdict to leave alone
// and judges nothing: it writes no verdict file at all, and the host reads no file as no word.
func TestAnObservationThatDoesNotReadFromTheFirstPollWritesNoVerdict(t *testing.T) {
	w := newWorld(t, floorLaunch...)
	w.beforeFirstJudge = func() { w.observe(`{"v":1,"SECRET":1}`) }
	l, c, res := w.running(0)
	w.polls(int(proto.KitAnnouncePeriod/floorPoll) + 1)
	w.logged("the observation could not be read")
	if v, there := w.verdictNow(); there {
		t.Fatalf("a verdict %q was written for an observation that never read", v.State)
	}
	c.code(0)
	l.expect(t, wire.KindEnd)
	l.code(0)
	exitOf(t, res, term.ExitOK)
}

// A verdict refreshed each announce period is read as fresh by the link, with a poll to spare.
func TestTheHeartbeatPeriodAndOnePollAreWithinTheVerdictBound(t *testing.T) {
	if proto.KitAnnouncePeriod+floorPoll >= proto.ModelVerdictFresh {
		t.Fatalf("a heartbeat each %v plus a poll of %v is not below the bound of %v", proto.KitAnnouncePeriod, floorPoll, proto.ModelVerdictFresh)
	}
}

// An observation that does not read is not a pass: the verdict stays unverified.
func TestAnObservationThatDoesNotReadStaysUnverified(t *testing.T) {
	w := newWorld(t, floorLaunch...)
	l, c, res := w.running(0)
	w.awaitVerdict("unverified")
	w.observe(`{"v":1,"SECRET":1}`)
	w.advance(floorPoll)
	w.logged("the observation could not be read")
	w.awaitVerdict("unverified")
	c.code(0)
	l.expect(t, wire.KindEnd)
	l.code(0)
	exitOf(t, res, term.ExitOK)
}

// A run with no floor records no verdict.
func TestARunWithNoFloorRecordsNoVerdict(t *testing.T) {
	w := newWorld(t, "--claude", "--kind", "host", "--", "claude")
	l, c, res := w.running(0)
	w.observe(`{"v":1,"model":"claude-haiku-5-5","effort":"low","at_ms":1}`)
	if _, there := w.verdictNow(); there {
		t.Fatal("a run with no floor has a verdict")
	}
	c.code(0)
	l.expect(t, wire.KindEnd)
	l.code(0)
	exitOf(t, res, term.ExitOK)
}

// Plan 00003 Task 3.3 unit 1: a seat's report.json carries the keeper's model verdict, so the host
// reads it from the one file it reads; it follows each change of the verdict.
func TestASeatsReportCarriesTheModelVerdict(t *testing.T) {
	w := newWorld(t, "--claude", "--kind", "host", "--role", "worker", "--floor", "opus-5.5", "--floor-effort", "high",
		"--desired", "DESIRED", "--", "claude")
	alpha := w.seat("alpha")
	w.writeDesired(desiredJSON(1, state.InboundRefuse, "alpha/1"))
	l, c, res := w.running(1)
	w.reported(l, alpha)
	awaitReportVerdict := func(want string) {
		t.Helper()
		w.eventually("a report with the "+want+" verdict", func() bool {
			v := w.report(alpha).ModelVerdict
			return v != nil && *v == want
		})
	}
	awaitReportVerdict("unverified")
	w.observe(`{"v":1,"model":"claude-opus-5-5","effort":"high","at_ms":1}`)
	w.advance(floorPoll)
	awaitReportVerdict("ok")
	w.observe(`{"v":1,"model":"claude-sonnet-5-5","effort":"high","at_ms":2}`)
	w.advance(floorPoll)
	awaitReportVerdict("below")
	c.code(0)
	l.expect(t, wire.KindEnd)
	l.code(0)
	exitOf(t, res, term.ExitOK)
}
