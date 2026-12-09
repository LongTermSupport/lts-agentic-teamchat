package proto

import "testing"

// Plan 00004 Task 2.2: a hand-off is timed by the question it handed off, whose origin_server_ts
// the event itself records. HandoffWait is the seconds left before the oldest question still open
// and unanswered has waited HandoffTimeoutS, 0 when it has; none pending when nothing waits.
func TestHandoffWaitCountsFromTheOldestOpenQuestion(t *testing.T) {
	r := newQuestionRoom(t, 0)
	if _, pending := r.index.HandoffWait(testNow); pending {
		t.Fatal("an empty index has a hand-off pending")
	}
	r.post(qid('a'), coordID, 600_000, questionPost(1, goodQuestion, ""))
	r.post(qid('b'), coordID, 100_000, questionPost(2, "Other\nContext: x\nQuestion: A or B?\nWhy a human: preference", ""))
	wait, pending := r.index.HandoffWait(testNow)
	if !pending || wait != HandoffTimeoutS-600 {
		t.Errorf("HandoffWait = %d, %v, want %d, true", wait, pending, HandoffTimeoutS-600)
	}
	late, latePending := r.index.HandoffWait(testNow + 2_000_000)
	if !latePending || late != 0 {
		t.Errorf("an expired hand-off waits %d s, pending %v, want 0, true", late, latePending)
	}
}

// A coordinator may ask the humans directly when the team has no active liaison, or when a question
// has waited out the hand-off timeout; otherwise it is told how long to wait, the whole timeout when
// nothing has been handed off yet.
func TestDirectIsAllowedOnlyWithoutALiaisonOrAfterTheTimeout(t *testing.T) {
	r := newQuestionRoom(t, 0)
	if wait, ok := DirectAllowed(testRoster(t), r.index, testNow); !ok || wait != 0 {
		t.Errorf("no liaison: %d, %v, want 0, true", wait, ok)
	}
	liaison := withLiaison(testRoster(t))
	if wait, ok := DirectAllowed(liaison, r.index, testNow); ok || wait != HandoffTimeoutS {
		t.Errorf("a liaison, nothing handed off: %d, %v, want %d, false", wait, ok, HandoffTimeoutS)
	}
	r.post(qid('a'), coordID, 600_000, questionPost(1, goodQuestion, ""))
	if wait, ok := DirectAllowed(liaison, r.index, testNow); ok || wait != HandoffTimeoutS-600 {
		t.Errorf("a liaison, a young question: %d, %v, want %d, false", wait, ok, HandoffTimeoutS-600)
	}
	if wait, ok := DirectAllowed(liaison, r.index, testNow+2_000_000); !ok || wait != 0 {
		t.Errorf("a liaison, an expired question: %d, %v, want 0, true", wait, ok)
	}
	liaison.Members[workerID] = RosterMember{Role: RoleLiaison, HumanText: true, Parked: true}
	if wait, ok := DirectAllowed(liaison, r.index, testNow); !ok || wait != 0 {
		t.Errorf("a parked liaison: %d, %v, want 0, true", wait, ok)
	}
}

func TestAnAnsweredQuestionIsNoPendingHandoff(t *testing.T) {
	r := newQuestionRoom(t, 0)
	r.post(qid('a'), coordID, 600_000, questionPost(1, goodQuestion, ""))
	r.post(qid('h'), aliceID, 500_000, humanPost("MIT", threadRel(qid('a'))))
	if wait, pending := r.index.HandoffWait(testNow); pending {
		t.Errorf("an answered question is pending, waiting %d s", wait)
	}
}
