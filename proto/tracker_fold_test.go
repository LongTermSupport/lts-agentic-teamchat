package proto

import (
	"strconv"
	"strings"
	"testing"
)

// Plan 00029, reader step (c): the tracker series in the question index. It is a second series
// of the same room, folded in stream order by every seat alike, with caps, and no record of it
// can say that it waits.

func trackerOpen(n int64, headline string) string {
	return `{"msgtype":"m.text","body":` + jsonString(TrackerName(int(n))+" "+headline) + `,"teamchat.tracker":{"v":1,"n":` +
		strconv.FormatInt(n, 10) + `}}`
}

func trackerThreadPost(n int64, root, extra string) string {
	rel := `{"rel_type":"m.thread","event_id":"` + root + `","is_falling_back":true,"m.in_reply_to":{"event_id":"` + root + `"}}`
	return `{"msgtype":"m.notice","body":"an update","m.relates_to":` + rel + `,"teamchat.tracker":{"v":1,"n":` +
		strconv.FormatInt(n, 10) + extra + `}}`
}

func (r *questionRoom) tracker(n int64) IndexedTracker {
	r.t.Helper()
	tr, ok := r.index.Tracker(n)
	if !ok {
		r.t.Fatalf("T%d is not indexed", n)
	}
	return tr
}

func (r *questionRoom) hasTracker(n int64) bool {
	r.t.Helper()
	_, ok := r.index.Tracker(n)
	return ok
}

// openTrackers opens n trackers numbered from first, each by its own event id.
func (r *questionRoom) openTrackers(first, n int64) {
	r.t.Helper()
	for i := range n {
		id := "$" + string(rune('A'+i%26)) + string(rune('a'+i/26)) + padID(41)
		r.post(id, coordID, 5000-i, trackerOpen(first+i, "Watch the release"))
	}
}

func padID(n int) string {
	b := make([]byte, n)
	for i := range b {
		b[i] = 'z'
	}
	return string(b)
}

func TestATrackerOpensInItsOwnSeriesAndLeavesTheQuestionsAlone(t *testing.T) {
	r := newQuestionRoom(t, 0)
	r.post(qid('a'), coordID, 9000, questionPost(1, goodQuestion, ""))
	r.post(qid('b'), coordID, 8000, trackerOpen(1, "Watch the release"))
	if tr := r.tracker(1); tr.EventID != qid('b') || tr.Headline != "Watch the release" || tr.Closed {
		t.Errorf("T1 = %+v", tr)
	}
	if r.index.Next() != 2 || r.index.Open() != 1 {
		t.Errorf("the question series moved: next %d, open %d", r.index.Next(), r.index.Open())
	}
	if q := r.question(1); q.EventID != qid('a') {
		t.Errorf("Q1 = %+v, a tracker took the question's number", q)
	}
	if len(r.index.Reminders(testNow+1_000_000_000)) != 0 {
		t.Error("a tracker made the index owe a reminder")
	}
}

func TestATrackerNumbersFromItsOwnSeriesAndNeverFromAPostsClaim(t *testing.T) {
	r := newQuestionRoom(t, 0)
	r.post(qid('a'), coordID, 9000, trackerOpen(1, "First"))
	r.post(qid('b'), coordID, 8000, trackerOpen(3, "Skips ahead"))
	r.post(qid('c'), coordID, 7000, trackerOpen(999, "Far ahead"))
	r.post(qid('d'), coordID, 6000, trackerOpen(1, "Takes the number again"))
	r.post(qid('e'), workerID, 5000, trackerOpen(2, "Second"))
	for _, n := range []int64{3, 999} {
		if r.hasTracker(n) {
			t.Errorf("T%d is counted though it is not the next number", n)
		}
	}
	if tr := r.tracker(1); tr.EventID != qid('a') {
		t.Errorf("T1 = %+v, a later post took its number", tr)
	}
	if tr := r.tracker(2); tr.EventID != qid('e') {
		t.Errorf("T2 = %+v, want the worker's post counted in order", tr)
	}
}

func TestOnlyAnAgentOpensATracker(t *testing.T) {
	r := newQuestionRoom(t, 0)
	r.post(qid('a'), aliceID, 9000, trackerOpen(1, "A human's post"))
	if r.hasTracker(1) {
		t.Error("a human's post opened a tracker")
	}
}

func TestATrackerThreadPostClosesAndReopensItAndStampsTheAgentPost(t *testing.T) {
	r := newQuestionRoom(t, 0)
	r.post(qid('a'), coordID, 9000, trackerOpen(1, "Watch the release"))
	r.post(qid('b'), coordID, 8000, trackerThreadPost(1, qid('a'), ""))
	if tr := r.tracker(1); tr.Closed || tr.LastAgentMs != testNow-8000 {
		t.Fatalf("after a plain post: %+v", tr)
	}
	r.post(qid('c'), coordID, 7000, trackerThreadPost(1, qid('a'), `,"close":true`))
	if tr := r.tracker(1); !tr.Closed {
		t.Fatalf("after the close: %+v", tr)
	}
	r.post(qid('d'), coordID, 6000, trackerThreadPost(1, qid('a'), `,"reopen":true`))
	if tr := r.tracker(1); tr.Closed {
		t.Fatalf("after the reopen: %+v", tr)
	}
}

func TestAThreadPostOfAnotherRootOrAnUnknownTrackerIsNotCounted(t *testing.T) {
	r := newQuestionRoom(t, 0)
	r.post(qid('a'), coordID, 9000, trackerOpen(1, "Watch the release"))
	r.post(qid('b'), coordID, 8000, trackerThreadPost(1, qid('z'), `,"close":true`))
	r.post(qid('c'), coordID, 7000, trackerThreadPost(2, qid('a'), `,"close":true`))
	if tr := r.tracker(1); tr.Closed {
		t.Errorf("a post in another root closed T1: %+v", tr)
	}
}

// The wire path that could make a tracker wait is the question thread key, which carries `wait`
// and `close`; a post of it in a T thread is never counted, and a tracker post never lands in a
// question's thread (reviewer F1).
func TestNoQuestionThreadPostReachesATrackerAndNoTrackerPostReachesAQuestion(t *testing.T) {
	r := newQuestionRoom(t, 0)
	r.post(qid('q'), coordID, 9000, questionPost(1, goodQuestion, ""))
	r.post(qid('t'), coordID, 8000, trackerOpen(1, "Watch the release"))

	// (iii) a question-thread post, even one that waits or closes, rooted at the tracker.
	r.post(qid('a'), coordID, 7000, threadPost(1, qid('t'), qid('t'), true))
	r.post(qid('b'), coordID, 6900, strings.Replace(threadPost(1, qid('t'), qid('t'), false), `"close":false`, `"wait":true`, 1))
	if tr := r.tracker(1); tr.Closed || tr.LastAgentMs != 0 {
		t.Errorf("a question thread post reached the tracker: %+v", tr)
	}
	if q := r.question(1); q.Attached != 0 || q.Closed || q.WaitingMs != r.question(1).AskedMs {
		t.Errorf("Q1 changed by a post that was for T1: %+v", q)
	}

	// (i) n differs from the number of the opening post the relation names.
	r.post(qid('c'), coordID, 6000, trackerThreadPost(5, qid('t'), `,"close":true`))
	// (ii) the root is a question, or no tracker opening at all.
	r.post(qid('d'), coordID, 5000, trackerThreadPost(1, qid('q'), `,"close":true`))
	r.post(qid('e'), coordID, 4000, trackerThreadPost(1, qid('y'), `,"close":true`))
	if tr := r.tracker(1); tr.Closed || tr.LastAgentMs != 0 {
		t.Errorf("a misrooted tracker post reached T1: %+v", tr)
	}
	if q := r.question(1); q.Closed {
		t.Errorf("a tracker post closed Q1: %+v", q)
	}
}

// A human's reply in a tracker thread is plain text with the thread relation: it stamps the
// tracker, shows the read-only mark until the next agent post, and neither attaches to a
// question, lists unattached nor makes anything wait (reviewer F2, owner T1).
func TestAHumansReplyInATrackerThreadShowsTheMarkWithoutWaiting(t *testing.T) {
	r := newQuestionRoom(t, 0)
	r.post(qid('t'), coordID, 9000, trackerOpen(1, "Watch the release"))
	if attached := r.post(qid('h'), aliceID, 8000, humanPost("Is this still running?", threadRel(qid('t')))); attached != 0 {
		t.Fatalf("a human's tracker reply attached to Q%d", attached)
	}
	tr := r.tracker(1)
	if tr.LastHumanMs != testNow-8000 || !tr.HumanPosted() {
		t.Fatalf("after the human reply: %+v, mark %v", tr, tr.HumanPosted())
	}
	if got := r.index.Unattached(); len(got) != 0 {
		t.Errorf("the reply was listed unattached: %+v", got)
	}
	if r.index.Open() != 0 || len(r.index.Reminders(testNow+1_000_000_000)) != 0 {
		t.Error("a human's reply in a tracker counted as a question or owed a reminder")
	}
	r.post(qid('a'), coordID, 7000, trackerThreadPost(1, qid('t'), ""))
	if tr := r.tracker(1); tr.HumanPosted() {
		t.Errorf("the next agent post did not clear the mark: %+v", tr)
	}
	r.post(qid('i'), aliceID, 6000, humanPost("And now?", threadRel(qid('t'))))
	r.post(qid('c'), coordID, 5000, trackerThreadPost(1, qid('t'), `,"close":true`))
	if tr := r.tracker(1); tr.HumanPosted() {
		t.Errorf("a closed tracker shows the mark: %+v", tr)
	}
}

func TestASecondOpeningOfAUsedNumberIsNotCounted(t *testing.T) {
	r := newQuestionRoom(t, 0)
	r.post(qid('a'), coordID, 9000, trackerOpen(1, "First"))
	r.post(qid('b'), coordID, 8000, trackerOpen(1, "Again"))
	if tr := r.tracker(1); tr.EventID != qid('a') || tr.Headline != "First" || r.index.TrackerNext() != 2 {
		t.Errorf("T1 = %+v, next %d", tr, r.index.TrackerNext())
	}
}

func TestTheThirtyThirdOpenTrackerInStreamOrderIsNotCountedByAnySeat(t *testing.T) {
	r := newQuestionRoom(t, 0)
	r.openTrackers(1, MaxOpenTrackers)
	r.post(qid('x'), coordID, 100, trackerOpen(MaxOpenTrackers+1, "One too many"))
	if r.hasTracker(MaxOpenTrackers + 1) {
		t.Fatal("the cap was passed")
	}
	// A rebuild of the same room, as another seat folds it, reaches the same index.
	other := newQuestionRoom(t, 0)
	for _, v := range r.seen {
		other.fold(v)
	}
	if other.hasTracker(MaxOpenTrackers+1) || !other.hasTracker(MaxOpenTrackers) {
		t.Error("a second seat folding the same room disagrees about the cap")
	}
	// Closing one frees a slot for the next open, which takes the next number.
	r.post(qid('y'), coordID, 90, trackerThreadPost(1, r.tracker(1).EventID, `,"close":true`))
	r.post(qid('w'), coordID, 80, trackerOpen(MaxOpenTrackers+1, "Now there is room"))
	if !r.hasTracker(MaxOpenTrackers + 1) {
		t.Error("a freed slot was not taken")
	}
}

func TestTheOldestClosedTrackerLeavesPastTheClosedCap(t *testing.T) {
	r := newQuestionRoom(t, 0)
	total := int64(MaxClosedTrackers + 1)
	for n := int64(1); n <= total; n++ {
		id := "$" + string(rune('A'+n%26)) + string(rune('a'+n/26)) + padID(41)
		r.post(id, coordID, 10000-2*n, trackerOpen(n, "Done soon"))
		r.post("$c"+string(rune('A'+n%26))+string(rune('a'+n/26))+padID(40), coordID, 10000-2*n-1, trackerThreadPost(n, id, `,"close":true`))
	}
	if r.hasTracker(1) || !r.hasTracker(total) {
		t.Errorf("the closed cap held wrongly: T1 present %v, T%d present %v", r.hasTracker(1), total, r.hasTracker(total))
	}
}
