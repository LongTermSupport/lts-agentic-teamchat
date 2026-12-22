package engine

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-go-kit/testkit/leakcheck"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/alarm"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/faketranscript"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/records"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/team"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// silentCall is one Silent the engine made.
type silentCall struct {
	team paths.TeamID
	s    team.SilentNotice
}

// recEnds records the engine's silent notices; the rest of the ends is fakeEnds'.
type recEnds struct {
	fakeEnds

	mu    sync.Mutex
	calls []silentCall
	err   error
}

func (r *recEnds) Silent(_ context.Context, t paths.TeamID, _ team.Notices, s team.SilentNotice) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.err != nil {
		return r.err
	}
	r.calls = append(r.calls, silentCall{t, s})
	return nil
}

func (r *recEnds) got() []silentCall {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.calls)
}

// alarmWorld is a proof world with team alpha held and the silent notices recorded.
type alarmWorld struct {
	*pworld

	a    paths.TeamID
	ends *recEnds
	obs  HookObserver
}

func newAlarmWorld(t *testing.T) *alarmWorld {
	t.Helper()
	return alarmWorldOf(t, newProofWorld(t))
}

func alarmWorldOf(t *testing.T, pw *pworld) *alarmWorld {
	t.Helper()
	aw := &alarmWorld{pworld: pw, a: tid(t, "alpha"), ends: &recEnds{}, obs: pw.e.HookObserver()}
	pw.live(aw.a)
	pw.local(func() { pw.e.ends = aw.ends })
	return aw
}

// settle runs every op the observer posted: its calls return before the state goroutine has taken them.
func (aw *alarmWorld) settleHooks() { aw.local(func() {}) }

func (aw *alarmWorld) accepted() {
	aw.obs.HookAccepted()
	aw.settleHooks()
}

func (aw *alarmWorld) refused(kind string) {
	aw.obs.HookRefused(kind)
	aw.settleHooks()
}

// minutes moves the clock n minutes, one at a time, each with the transcript growing and the
// proof having seen it; the timer's fire is waited for at the end of each minute.
func (aw *alarmWorld) minutes(n int, each func()) {
	aw.t.Helper()
	for range n {
		aw.clk.Advance(time.Minute)
		aw.tr.Noise(1)
		aw.pokeAndSee()
		if each != nil {
			each()
		}
	}
}

// pokeAndSee has the proof read the transcript and waits until it has seen the growth now.
func (aw *alarmWorld) pokeAndSee() {
	aw.t.Helper()
	aw.local(aw.e.pokeProof)
	path := aw.tr.Path()
	aw.until(func() bool {
		m := aw.e.proof.marks[path]
		return m != nil && m.high == fileSize(aw.t, path)
	})
}

func (aw *alarmWorld) waitCalls(n int) []silentCall {
	aw.t.Helper()
	aw.until(func() bool { return len(aw.ends.got()) >= n })
	got := aw.ends.got()
	if len(got) != n {
		aw.t.Fatalf("%d silent notices, want %d: %+v", len(got), n, got)
	}
	return got
}

// The real case (issue 186): one hook accepted, then only refusals, the transcript growing every
// minute for 15 minutes with a delivery unproven: exactly one notice, to the one team, none more
// however long the silence goes on; a later accepted hook ends the episode, and 15 more silent
// minutes report again.
func TestTheRealCaseOneNoticePerEpisode(t *testing.T) {
	aw := newAlarmWorld(t)
	aw.accepted()
	aw.deliver(aw.a, false, humanItem(aw.a, 1, startWall, "hello"))
	aw.minutes(14, func() { aw.refused("chain") })
	if got := aw.ends.got(); len(got) != 0 {
		t.Fatalf("a notice at 14 minutes: %+v", got)
	}
	aw.minutes(1, func() { aw.refused("chain") })
	first := aw.waitCalls(1)[0]
	if first.team != aw.a || first.s.Reason != alarm.ReasonUnacknowledged {
		t.Fatalf("first notice %+v", first)
	}
	for _, want := range []string{"15 min", "1 delivery", "oldest", "transcript last grew", "min ago", "last accepted hook 15 min ago", "chain 1"} {
		if !strings.Contains(first.s.Text, want) {
			t.Fatalf("text lacks %q: %q", want, first.s.Text)
		}
	}
	aw.minutes(10, func() { aw.refused("chain") })
	aw.waitCalls(1)

	aw.accepted()
	aw.minutes(15, func() { aw.refused("chain") })
	second := aw.waitCalls(2)[1]
	if second.s.EpisodeMS == first.s.EpisodeMS {
		t.Fatalf("both episodes are %d: the second is the same event", first.s.EpisodeMS)
	}
	if second.s.EpisodeMS <= first.s.EpisodeMS {
		t.Fatalf("episodes %d then %d", first.s.EpisodeMS, second.s.EpisodeMS)
	}
}

// A delivery unanswered for 15 minutes with no refusal is one notice, unacknowledged; a proof
// ends the episode and the next unanswered one is a second.
func TestAnUnansweredDeliveryIsOneNoticeUntilProven(t *testing.T) {
	aw := newAlarmWorld(t)
	text := aw.deliver(aw.a, false, humanItem(aw.a, 1, startWall, "hello"))
	aw.clk.Advance(14 * time.Minute)
	aw.settleHooks()
	if got := aw.ends.got(); len(got) != 0 {
		t.Fatalf("a notice at 14 minutes: %+v", got)
	}
	aw.clk.Advance(time.Minute)
	got := aw.waitCalls(1)[0]
	if got.s.Reason != alarm.ReasonUnacknowledged || !strings.Contains(got.s.Text, "no refused hooks") {
		t.Fatalf("notice %+v", got)
	}
	aw.tr.Record(text, faketranscript.Busy, 0)
	aw.settled(aw.a)
	aw.deliver(aw.a, false, humanItem(aw.a, 2, startWall+1, "again"))
	aw.clk.Advance(15 * time.Minute)
	aw.waitCalls(2)
}

// A delivery the proof declared missing is still owed: the notice names it all the same.
func TestAMissingDeliveryIsStillOwed(t *testing.T) {
	aw := newAlarmWorld(t)
	aw.deliver(aw.a, true, humanItem(aw.a, 1, startWall, "hello"))
	aw.clk.Advance(quietAfter + time.Second)
	aw.until(func() bool { return len(aw.e.teams[aw.a].store.Missed) == 1 })
	aw.clk.Advance(15 * time.Minute)
	got := aw.waitCalls(1)[0]
	if got.s.Reason != alarm.ReasonUnacknowledged || !strings.Contains(got.s.Text, "1 delivery") {
		t.Fatalf("notice %+v", got)
	}
}

// Refused hooks alone, with no delivery owed, are the hooks-refused reason; in a delivery mode
// with no transcript proof they are the only reason there is.
func TestRefusedHooksAloneAreTheHooksRefusedReason(t *testing.T) {
	for _, delivery := range []string{state.DeliverySocket, state.DeliveryWait, state.DeliveryNone} {
		t.Run(delivery, func(t *testing.T) {
			aw := alarmWorldOf(t, proofWorldOf(newDeliveryWorld(t, delivery)))
			aw.refused("socket")
			aw.clk.Advance(15 * time.Minute)
			got := aw.waitCalls(1)[0]
			if got.s.Reason != alarm.ReasonHooksRefused || !strings.Contains(got.s.Text, "socket 1") {
				t.Fatalf("notice %+v", got)
			}
		})
	}
}

// A delivery written where there is no transcript proof is never owed: a wait or none seat with
// accepted hooks and nothing refused says nothing however long it is quiet.
func TestNoProofNoUnprovenAlarm(t *testing.T) {
	aw := alarmWorldOf(t, proofWorldOf(newDeliveryWorld(t, state.DeliveryWait)))
	aw.accepted()
	aw.clk.Advance(time.Hour)
	aw.settleHooks()
	if got := aw.ends.got(); len(got) != 0 {
		t.Fatalf("notices %+v", got)
	}
}

// Items persisted and not written (held back by a flood limit, or not yet delivered) are not owed.
func TestPendingItemsAreNotOwed(t *testing.T) {
	aw := newAlarmWorld(t)
	aw.persist(aw.a, humanItem(aw.a, 1, startWall, "hello"))
	aw.clk.Advance(time.Hour)
	aw.settleHooks()
	if got := aw.ends.got(); len(got) != 0 {
		t.Fatalf("notices %+v", got)
	}
}

// A seat that is parked, or whose team is stopped, or whose session's socket is gone is not
// reported; once it is live again the owed state is reported at once.
func TestNoNoticeForASeatThatIsParkedOrGone(t *testing.T) {
	aw := newAlarmWorld(t)
	aw.accepted()
	aw.refused("chain")
	parked := roster(aw.a)
	m := parked.Members[agent(aw.a, 1)]
	m.Parked = true
	parked.Members[agent(aw.a, 1)] = m
	aw.fake(aw.a).notices.set(parked)
	aw.clk.Advance(30 * time.Minute)
	aw.settleHooks()
	if got := aw.ends.got(); len(got) != 0 {
		t.Fatalf("a parked seat was reported: %+v", got)
	}
	aw.fake(aw.a).notices.set(roster(aw.a))
	aw.local(aw.e.publish)
	aw.clk.Advance(time.Second)
	aw.waitCalls(1)

	gone := alarmWorldOf(t, aw.another())
	gone.refused("chain")
	gone.local(func() { gone.e.sess.gone = true })
	gone.clk.Advance(30 * time.Minute)
	gone.settleHooks()
	if got := gone.ends.got(); len(got) != 0 {
		t.Fatalf("a seat whose socket is gone was reported: %+v", got)
	}
}

// A failed send is shown in status, never passed over, and a sign of life clears it.
func TestAFailedNoticeIsShownInStatus(t *testing.T) {
	aw := newAlarmWorld(t)
	aw.ends.err = errors.New("homeserver down")
	aw.refused("chain")
	aw.clk.Advance(15 * time.Minute)
	aw.until(func() bool { return len(aw.e.alarm.failed) > 0 })
	problems := aw.alarmProblemsNow()
	if len(problems) < 1 || !strings.Contains(problems[len(problems)-1].What, "homeserver down") || problems[0].Fix == "" {
		t.Fatalf("problems %+v", problems)
	}
	if !strings.Contains(aw.log.String(), "homeserver down") {
		t.Fatalf("link.log %q", aw.log.String())
	}
	aw.accepted()
	if got := aw.alarmProblemsNow(); len(got) != 0 {
		t.Fatalf("problems after a sign of life: %+v", got)
	}
}

func (aw *alarmWorld) alarmProblemsNow() []records.TeamProblem {
	var out []records.TeamProblem
	aw.local(func() { out = aw.e.alarmProblems() })
	return out
}

// A reported episode is named in status, with the next step; and the check that cannot tell, a
// socket told with no transcript to prove deliveries by, is named too.
func TestStatusNamesTheAlarmAndTheCheckThatCannotTell(t *testing.T) {
	aw := newAlarmWorld(t)
	aw.refused("chain")
	aw.clk.Advance(15 * time.Minute)
	aw.waitCalls(1)
	var found bool
	for _, r := range aw.statusRecords(&aw.a) {
		tm, ok := r.(records.Team)
		if !ok {
			continue
		}
		for _, p := range tm.Problems {
			found = found || strings.Contains(p.What, "silent") && p.Fix != ""
		}
	}
	if !found {
		t.Fatal("status does not name the silent seat")
	}

	blind := newDeliveryWorld(t, state.DeliverySocket)
	b := tid(t, "bravo")
	blind.live(b)
	check(t, blind.e.SetSession(t.Context(), SessionFacts{Socket: testSocket, Token: testToken}))
	var got []records.TeamProblem
	blind.local(func() { got = blind.e.alarmProblems() })
	if len(got) != 1 || !strings.Contains(got[0].What, "cannot tell") || got[0].Fix == "" {
		t.Fatalf("problems %+v", got)
	}
}

// The wording of the notice: anonymous plain text, ages in minutes, the refusals by kind in
// order, and the absence of a fact said as such.
func TestSilentTextWording(t *testing.T) {
	full := silentText(alarm.Report{
		OldestID: "3f9c2a71", Unproven: 3, SilentFor: 15*time.Minute + 30*time.Second,
		TranscriptGrewAgo: 2 * time.Minute, LastHookAgo: 17 * time.Minute,
		Refusals: map[string]int{"socket": 2, "chain": 14}, Reason: alarm.ReasonUnacknowledged,
	})
	want := "no sign of life for 15 min; 3 deliveries unproven (oldest 3f9c2a71); transcript last grew 2 min ago; last accepted hook 17 min ago; refused hooks: chain 14, socket 2"
	if full != want {
		t.Fatalf("text %q, want %q", full, want)
	}
	bare := silentText(alarm.Report{SilentFor: 20 * time.Minute, TranscriptGrewAgo: -1, LastHookAgo: -1, Refusals: map[string]int{}, Reason: alarm.ReasonHooksRefused})
	want = "no sign of life for 20 min; no delivery unproven; transcript growth not seen since the link started; no hook accepted since the link started; no refused hooks"
	if bare != want {
		t.Fatalf("text %q, want %q", bare, want)
	}
	if got := silentText(alarm.Report{Unproven: 1, OldestID: "x", SilentFor: time.Minute, TranscriptGrewAgo: -1, LastHookAgo: -1, Refusals: map[string]int{}}); !strings.Contains(got, "1 delivery unproven") {
		t.Fatalf("singular: %q", got)
	}
}

// A silent text passes the composer's screen as a notice body and is a notice reason of the
// closed set.
func TestSilentReasonsAreTheClosedSet(t *testing.T) {
	for _, r := range []string{alarm.ReasonUnacknowledged, alarm.ReasonHooksRefused} {
		if !slices.Contains(proto.SilentReasons, r) {
			t.Fatalf("%q is not a silent reason", r)
		}
	}
}

// The window is a setting with the 15 minute default.
func TestTheSilenceWindowIsASettingWithADefault(t *testing.T) {
	if silentAfter != 15*time.Minute {
		t.Fatalf("silentAfter = %v", silentAfter)
	}
	pw := proofWorldOf(buildDeliveryWorldWith(t, state.DeliverySocket, func(c *Config) { c.SilentAfter = 5 * time.Minute }))
	aw := alarmWorldOf(t, pw)
	aw.refused("chain")
	aw.clk.Advance(5 * time.Minute)
	aw.waitCalls(1)
}

// buildDeliveryWorldWith is a delivery world whose engine config is prepared by prep first.
func buildDeliveryWorldWith(t *testing.T, delivery string, prep func(*Config)) *dworld {
	t.Helper()
	leakcheck.Check(t)
	dw := &dworld{dial: newFakeDialer()}
	dw.world = buildWorld(t, delivery, func(c *Config) {
		c.Inbox = dw.dial
		c.OnUnusable = dw.recordUnusable
		prep(c)
	}, func(e *Engine) { e.hit = dw.hit })
	dw.transcript = filepath.Join(t.TempDir(), "session.jsonl")
	check(t, os.WriteFile(dw.transcript, []byte("{\"type\":\"user\"}\n"), 0o600))
	return dw
}
