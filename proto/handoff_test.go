package proto

import "testing"

// Plan 00004 Task 2.2: a hand-off is timed by the question it handed off, whose origin_server_ts
// the event itself records. HandoffWait is the seconds left before the newest question still open
// and unanswered has waited the hand-off timeout (the roster's liaison_handoff_s), 0 when it has;
// none pending when nothing waits (issue 148: a stale open question must not bypass the timeout).
func TestHandoffWaitCountsFromTheNewestOpenQuestion(t *testing.T) {
	timeout := DefaultLimits().LiaisonHandoffS
	r := newQuestionRoom(t, 0)
	if _, pending := r.index.HandoffWait(testNow, timeout); pending {
		t.Fatal("an empty index has a hand-off pending")
	}
	r.post(qid('a'), coordID, 600_000, questionPost(1, goodQuestion, ""))
	r.post(qid('b'), coordID, 100_000, questionPost(2, "Other\nContext: x\nQuestion: A or B?\nWhy a human: preference", ""))
	wait, pending := r.index.HandoffWait(testNow, timeout)
	if !pending || wait != timeout-100 {
		t.Errorf("HandoffWait = %d, %v, want %d, true", wait, pending, timeout-100)
	}
	late, latePending := r.index.HandoffWait(testNow+2_000_000, timeout)
	if !latePending || late != 0 {
		t.Errorf("an expired hand-off waits %d s, pending %v, want 0, true", late, latePending)
	}
}

// A coordinator may ask the humans directly when the team has no active liaison, or when a question
// has waited out the hand-off timeout; otherwise it is told how long to wait, the whole timeout when
// nothing has been handed off yet.
func TestDirectIsAllowedOnlyWithoutALiaisonOrAfterTheTimeout(t *testing.T) {
	timeout := DefaultLimits().LiaisonHandoffS
	r := newQuestionRoom(t, 0)
	if wait, ok := DirectAllowed(testRoster(t), r.index, testNow); !ok || wait != 0 {
		t.Errorf("no liaison: %d, %v, want 0, true", wait, ok)
	}
	liaison := withLiaison(testRoster(t))
	if wait, ok := DirectAllowed(liaison, r.index, testNow); ok || wait != timeout {
		t.Errorf("a liaison, nothing handed off: %d, %v, want %d, false", wait, ok, timeout)
	}
	r.post(qid('a'), coordID, 600_000, questionPost(1, goodQuestion, ""))
	if wait, ok := DirectAllowed(liaison, r.index, testNow); ok || wait != timeout-600 {
		t.Errorf("a liaison, a young question: %d, %v, want %d, false", wait, ok, timeout-600)
	}
	if wait, ok := DirectAllowed(liaison, r.index, testNow+2_000_000); !ok || wait != 0 {
		t.Errorf("a liaison, an expired question: %d, %v, want 0, true", wait, ok)
	}
	liaison.Members[workerID] = RosterMember{Role: RoleLiaison, HumanText: true, Parked: true}
	if wait, ok := DirectAllowed(liaison, r.index, testNow); !ok || wait != 0 {
		t.Errorf("a parked liaison: %d, %v, want 0, true", wait, ok)
	}
}

// A question asked long ago (while the liaison was parked, say) and still open does not open
// --direct for the questions asked since: the newest question's own age is what is timed.
func TestAStaleOpenQuestionDoesNotBypassTheTimeout(t *testing.T) {
	timeout := DefaultLimits().LiaisonHandoffS
	r := newQuestionRoom(t, 0)
	liaison := withLiaison(testRoster(t))
	r.post(qid('a'), coordID, (timeout+3000)*1000, questionPost(1, goodQuestion, ""))
	if wait, ok := DirectAllowed(liaison, r.index, testNow); !ok || wait != 0 {
		t.Fatalf("only the stale question: %d, %v, want 0, true", wait, ok)
	}
	r.post(qid('b'), coordID, 10_000, questionPost(2, "Other\nContext: x\nQuestion: A or B?\nWhy a human: preference", ""))
	if wait, ok := DirectAllowed(liaison, r.index, testNow); ok || wait != timeout-10 {
		t.Errorf("a stale and a young question: %d, %v, want %d, false", wait, ok, timeout-10)
	}
}

// AsParked is the roster as the hand-off reads it once a liaison is found absent (issue 148, D10):
// that member is parked in the copy, so it is no active liaison, and the roster it was taken from is
// not touched. A handle that is no member leaves the roster as it was.
func TestAsParkedMarksOnlyACopy(t *testing.T) {
	r := withLiaison(testRoster(t))
	id, ok := r.Liaison()
	if !ok {
		t.Fatal("no liaison in the fixture")
	}
	away := r.AsParked(id)
	if _, active := away.Liaison(); active {
		t.Error("the copy still has an active liaison")
	}
	if _, active := r.Liaison(); !active {
		t.Error("the original lost its liaison")
	}
	if same := r.AsParked("@nobody:example"); len(same.Members) != len(r.Members) {
		t.Errorf("an unknown handle changed the roster: %d members, want %d", len(same.Members), len(r.Members))
	}
}

func TestAnAnsweredQuestionIsNoPendingHandoff(t *testing.T) {
	r := newQuestionRoom(t, 0)
	r.post(qid('a'), coordID, 600_000, questionPost(1, goodQuestion, ""))
	r.post(qid('h'), aliceID, 500_000, humanPost("MIT", threadRel(qid('a'))))
	if wait, pending := r.index.HandoffWait(testNow, DefaultLimits().LiaisonHandoffS); pending {
		t.Errorf("an answered question is pending, waiting %d s", wait)
	}
}

// The hand-off timeout is the team's own limit: a roster that sets liaison_handoff_s to 600 s opens
// --direct once a question has waited 600 s, and not before.
func TestTheHandoffTimeoutIsTheRostersLimit(t *testing.T) {
	r := newQuestionRoom(t, 0)
	liaison := withLiaison(testRoster(t))
	liaison.Limits.LiaisonHandoffS = 600
	r.post(qid('a'), coordID, 599_000, questionPost(1, goodQuestion, ""))
	if wait, ok := DirectAllowed(liaison, r.index, testNow); ok || wait != 1 {
		t.Errorf("a second short of the limit: %d, %v, want 1, false", wait, ok)
	}
	if wait, ok := DirectAllowed(liaison, r.index, testNow+1_000); !ok || wait != 0 {
		t.Errorf("at the limit: %d, %v, want 0, true", wait, ok)
	}
}
