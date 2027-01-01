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

	mu       sync.Mutex
	calls    []silentCall
	attempts []silentAttempt
	err      error
	// failFirst is how many sends to each team still fail before one succeeds.
	failFirst map[paths.TeamID]int
	now       func() time.Duration
}

// silentAttempt is one send the engine made, successful or not, at the clock's boot time.
type silentAttempt struct {
	team paths.TeamID
	at   time.Duration
	txn  int64
}

func (r *recEnds) Silent(_ context.Context, t paths.TeamID, _ team.Notices, s team.SilentNotice) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.attempts = append(r.attempts, silentAttempt{t, r.now(), s.EpisodeMS})
	if r.err != nil {
		return r.err
	}
	if r.failFirst[t] > 0 {
		r.failFirst[t]--
		return errors.New("homeserver down")
	}
	r.calls = append(r.calls, silentCall{t, s})
	return nil
}

func (r *recEnds) tried() []silentAttempt {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.attempts)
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
	aw := &alarmWorld{pworld: pw, a: tid(t, "alpha"), ends: &recEnds{now: pw.clk.Boot, failFirst: map[paths.TeamID]int{}}, obs: pw.e.HookObserver()}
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

// refusing is a refusal now and one more at the end of each of n minutes: refusals that keep arriving.
func (aw *alarmWorld) refusing(n int, kind string) {
	aw.t.Helper()
	aw.refused(kind)
	for range n {
		aw.clk.Advance(time.Minute)
		aw.refused(kind)
	}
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
	d := first.s.Detail
	if d == nil || !d.Valid() || d.Unproven != 1 || d.SilentMin != 15 || d.HookMin != 15 || d.GrewMin != 1 || d.ToolMin != proto.NotSeen ||
		!strings.Contains(first.s.Text, d.Oldest) {
		t.Fatalf("the notice's detail is %+v", d)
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
			aw.refusing(15, "socket")
			got := aw.waitCalls(1)[0]
			if got.s.Reason != alarm.ReasonHooksRefused || !strings.Contains(got.s.Text, "socket 15") {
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
	aw.refusing(5, "chain")
	parked := roster(aw.a)
	m := parked.Members[agent(aw.a, 1)]
	m.Parked = true
	parked.Members[agent(aw.a, 1)] = m
	aw.fake(aw.a).notices.set(parked)
	aw.refusing(30, "chain")
	if got := aw.ends.got(); len(got) != 0 {
		t.Fatalf("a parked seat was reported: %+v", got)
	}
	aw.fake(aw.a).notices.set(roster(aw.a))
	aw.local(aw.e.publish)
	aw.clk.Advance(time.Second)
	aw.waitCalls(1)

	gone := alarmWorldOf(t, aw.another())
	gone.refusing(5, "chain")
	gone.local(func() { gone.e.sess.gone = true })
	gone.refusing(30, "chain")
	if got := gone.ends.got(); len(got) != 0 {
		t.Fatalf("a seat whose socket is gone was reported: %+v", got)
	}
}

// A failed send is shown in status, never passed over, and a sign of life clears it.
func TestAFailedNoticeIsShownInStatus(t *testing.T) {
	aw := newAlarmWorld(t)
	aw.ends.err = errors.New("homeserver down")
	aw.refusing(15, "chain")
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
	aw.refusing(15, "chain")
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

	blind := buildDeliveryWorld(t, state.DeliverySocket)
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
	want = "no sign of life for 20 min; no delivery unproven; no transcript growth recorded since the link started; no hook accepted since the link started; no refused hooks"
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
	aw.refusing(5, "chain")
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

// A tool hook is neither a sign of life nor a refusal: it does not end an episode, and the notice
// carries how long ago the last one ran.
func TestToolHooksAreReportedAndNeverASignOfLife(t *testing.T) {
	aw := newAlarmWorld(t)
	aw.deliver(aw.a, false, humanItem(aw.a, 1, startWall, "hello"))
	aw.clk.Advance(10 * time.Minute)
	aw.obs.ToolHook()
	aw.settleHooks()
	aw.clk.Advance(5 * time.Minute)
	got := aw.waitCalls(1)[0]
	if d := got.s.Detail; d == nil || d.ToolMin != 5 || d.SilentMin != 15 {
		t.Fatalf("detail %+v", got.s.Detail)
	}
	aw.obs.ToolHook()
	aw.settleHooks()
	aw.clk.Advance(time.Hour)
	aw.waitCalls(1)
	if got := aw.alarmProblemsNow(); len(got) == 0 || !strings.Contains(got[0].What, "silent") {
		t.Fatalf("a tool hook cleared the reported episode: %+v", got)
	}
}

// The hook queue holds one entry per refusal kind, however many refusals arrive before the state
// goroutine takes it; an accepted hook drops the refusals before it and holds one entry itself.
func TestARefusalFloodQueuesOneEntryPerKind(t *testing.T) {
	aw := newAlarmWorld(t)
	kinds := []string{"chain", "socket", "other"}
	aw.local(func() {
		for i := range 100000 {
			aw.obs.HookRefused(kinds[i%len(kinds)])
		}
		if n := aw.e.hookBacklog(); n != len(kinds) {
			t.Errorf("%d queue entries for 100000 refusals of %d kinds", n, len(kinds))
		}
		aw.obs.HookAccepted()
		aw.obs.HookAccepted()
		if n := aw.e.hookBacklog(); n != 1 {
			t.Errorf("%d queue entries after accepted hooks, want 1", n)
		}
		aw.obs.HookRefused("socket")
		aw.obs.HookRefused("socket")
		aw.obs.ToolHook()
		aw.obs.ToolHook()
		if n := aw.e.hookBacklog(); n != 3 {
			t.Errorf("%d queue entries, want accepted, socket and a tool hook", n)
		}
	})
	aw.settleHooks()
	aw.refusing(15, "socket")
	got := aw.waitCalls(1)[0]
	if !strings.Contains(got.s.Text, "refused hooks: socket 17") || strings.Contains(got.s.Text, "chain") {
		t.Fatalf("the refusals before the accepted hook were kept, or the count is wrong: %q", got.s.Text)
	}
}

func TestRetryDelayDoublesToTheCap(t *testing.T) {
	want := []time.Duration{time.Minute, 2 * time.Minute, 4 * time.Minute, 8 * time.Minute, 15 * time.Minute, 15 * time.Minute}
	for i, w := range want {
		if got := retryDelay(i + 1); got != w {
			t.Errorf("retryDelay(%d) = %v, want %v", i+1, got, w)
		}
	}
	if got := retryDelay(1000); got != 15*time.Minute {
		t.Errorf("retryDelay(1000) = %v", got)
	}
}

// A notice that could not be sent is sent again, to that team, at 1, 2 then 4 minutes, until it is
// sent; the same episode is the same transaction every time, and one notice is made.
func TestAFailedNoticeIsSentAgainWithBackoff(t *testing.T) {
	aw := newAlarmWorld(t)
	start := aw.clk.Boot()
	aw.ends.failFirst[aw.a] = 2
	aw.refusing(15, "chain")
	aw.until(func() bool { return len(aw.ends.tried()) == 1 })
	aw.awaitDue(time.Minute)
	aw.clk.Advance(time.Minute)
	aw.until(func() bool { return len(aw.ends.tried()) == 2 })
	aw.awaitDue(2 * time.Minute)
	aw.clk.Advance(2 * time.Minute)
	aw.waitCalls(1)
	tried := aw.ends.tried()
	if len(tried) != 3 {
		t.Fatalf("%d attempts: %+v", len(tried), tried)
	}
	for i, at := range []time.Duration{15 * time.Minute, 16 * time.Minute, 18 * time.Minute} {
		if tried[i].at != start+at || tried[i].txn != tried[0].txn {
			t.Errorf("attempt %d at %v with episode %d, want %v with episode %d", i, tried[i].at-start, tried[i].txn, at, tried[0].txn)
		}
	}
	aw.clk.Advance(time.Hour)
	aw.settleHooks()
	if n := len(aw.ends.tried()); n != 3 {
		t.Fatalf("%d attempts after the notice was sent", n)
	}
	if got := aw.alarmProblemsNow(); len(got) != 1 || strings.Contains(got[0].What, "not sent") {
		t.Fatalf("status after the retry: %+v", got)
	}
}

// Each team is retried on its own: the team whose send went through is not sent again, and the one
// that failed is.
func TestEachTeamIsRetriedOnItsOwn(t *testing.T) {
	aw := newAlarmWorld(t)
	b := tid(t, "bravo")
	aw.live(b)
	aw.ends.failFirst[aw.a] = 1
	aw.refusing(15, "chain")
	aw.until(func() bool { return len(aw.ends.tried()) == 2 })
	aw.awaitDue(time.Minute)
	aw.clk.Advance(time.Minute)
	calls := aw.waitCalls(2)
	if calls[0].team != b || calls[1].team != aw.a {
		t.Fatalf("calls %+v", calls)
	}
	aw.clk.Advance(time.Hour)
	aw.settleHooks()
	if n := len(aw.ends.tried()); n != 3 {
		t.Fatalf("%d attempts, want 3: %+v", n, aw.ends.tried())
	}
}

// A sign of life ends the retries: no send is made after it for the episode that ended.
func TestASignOfLifeStopsTheRetries(t *testing.T) {
	aw := newAlarmWorld(t)
	aw.ends.err = errors.New("homeserver down")
	aw.refusing(15, "chain")
	aw.until(func() bool { return len(aw.ends.tried()) == 1 })
	aw.awaitDue(time.Minute)
	aw.accepted()
	aw.clk.Advance(2 * time.Hour)
	aw.settleHooks()
	if n := len(aw.ends.tried()); n != 1 {
		t.Fatalf("%d attempts after a sign of life", n)
	}
}

// bravoDown is a world with a second team held and down when the report is made: the report is at
// the 15th minute, the notice goes to alpha, and bravo is waited for.
func bravoDown(t *testing.T) (*alarmWorld, paths.TeamID) {
	t.Helper()
	aw := newAlarmWorld(t)
	b := tid(t, "bravo")
	aw.live(b)
	aw.e.SetHealth(b, team.Health{Down: true})
	aw.refusing(15, "chain")
	calls := aw.waitCalls(1)
	if calls[0].team != aw.a {
		t.Fatalf("the first notice went to %v, want alpha", calls[0].team)
	}
	armed := false
	aw.local(func() { armed = aw.e.alarm.retry[b] != nil })
	if !armed {
		t.Fatalf("no retry is armed for the team that could not post at the report")
	}
	return aw, b
}

// retried moves the clock one retry delay on, the timer waited for, and lets the state goroutine
// take what it fired.
func (aw *alarmWorld) retried(d time.Duration) {
	aw.t.Helper()
	aw.awaitDue(d)
	aw.clk.Advance(d)
	aw.settleHooks()
}

// A team that cannot post at the report is skipped, and its notice is sent when it can: one notice
// to alpha at the report, one to bravo at the retry that follows its coming up, none twice, all of
// the one episode.
func TestATeamDownAtTheReportIsToldWhenItComesUp(t *testing.T) {
	aw, b := bravoDown(t)
	start := aw.clk.Boot() - 15*time.Minute
	aw.retried(time.Minute)
	aw.awaitDue(2 * time.Minute)
	aw.clk.Advance(time.Minute)
	aw.e.SetHealth(b, team.Health{})
	aw.settleHooks()
	if n := len(aw.ends.tried()); n != 1 {
		t.Fatalf("%d attempts before the retry that follows bravo coming up: %+v", n, aw.ends.tried())
	}
	aw.clk.Advance(time.Minute)
	aw.waitCalls(2)
	tried := aw.ends.tried()
	if len(tried) != 2 || tried[1].team != b || tried[1].at != start+18*time.Minute || tried[1].txn != tried[0].txn {
		t.Fatalf("attempts %+v, want one to alpha then one to bravo at 18 minutes of the same episode", tried)
	}
	aw.clk.Advance(time.Hour)
	aw.settleHooks()
	if n := len(aw.ends.tried()); n != 2 {
		t.Fatalf("%d attempts after both were told: %+v", n, aw.ends.tried())
	}
	if got := aw.alarmProblemsNow(); len(got) != 1 {
		t.Fatalf("status after both were told: %+v", got)
	}
}

// A sign of life before the team comes up cancels its notice.
func TestASignOfLifeCancelsTheNoticeOfATeamThatWasDown(t *testing.T) {
	aw, b := bravoDown(t)
	aw.retried(time.Minute)
	aw.awaitDue(2 * time.Minute)
	aw.accepted()
	aw.e.SetHealth(b, team.Health{})
	aw.clk.Advance(2 * time.Hour)
	aw.settleHooks()
	if tried := aw.ends.tried(); len(tried) != 1 {
		t.Fatalf("attempts after a sign of life: %+v", tried)
	}
}

// A team that never comes up is tried again at 1, 2, 4, 8 minutes then every 15, and a sign of life
// ends it.
func TestATeamThatNeverComesUpIsRetriedToTheCapUntilALife(t *testing.T) {
	aw, _ := bravoDown(t)
	for _, d := range []time.Duration{time.Minute, 2 * time.Minute, 4 * time.Minute, 8 * time.Minute, 15 * time.Minute, 15 * time.Minute} {
		aw.retried(d)
	}
	aw.awaitDue(15 * time.Minute)
	aw.accepted()
	aw.clk.Advance(2 * time.Hour)
	aw.settleHooks()
	if tried := aw.ends.tried(); len(tried) != 1 {
		t.Fatalf("attempts of a team that never came up: %+v", tried)
	}
}
