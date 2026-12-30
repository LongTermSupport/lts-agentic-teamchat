package proto

import (
	"slices"
	"testing"
)

// Plan 00002 Task 1.7: a coordinator promoted over a room it did not hold is owed each human post
// that no agent answered, from the index alone: the unanswered posts of each question in question
// order, then the posts attached to none, oldest first.
func TestUnansweredPostsAreEveryHumanPostNoAgentAnswered(t *testing.T) {
	r := newQuestionRoom(t, 0)
	q1, q2 := qid('a'), qid('b')
	answered, open1, open2, loose := qid('c'), qid('d'), qid('e'), qid('f')
	r.post(q1, coordID, 9000, questionPost(1, goodQuestion, ""))
	r.post(q2, coordID, 8900, questionPost(2, goodQuestion, ""))
	r.post(answered, aliceID, 8000, humanPost("MIT", threadRel(q1)))
	r.post(qid('t'), coordID, 7000, threadPost(1, q1, answered, false))
	r.post(open1, aliceID, 6000, humanPost("and the logo", threadRel(q1)))
	r.post(open2, aliceID, 5000, humanPost("the second one", threadRel(q2)))
	r.post(loose, aliceID, 4000, humanPost("a post about nothing yet", ""))

	ids, beyond := r.index.UnansweredPosts()
	if want := []string{open1, open2, loose}; !slices.Equal(ids, want) {
		t.Errorf("unanswered posts %v, want %v", ids, want)
	}
	if beyond != 0 {
		t.Errorf("%d unanswered posts beyond the index's names, want none", beyond)
	}
}

func TestAnIndexWithNoHumanPostOwesNone(t *testing.T) {
	r := newQuestionRoom(t, 0)
	r.post(qid('a'), coordID, 9000, questionPost(1, goodQuestion, ""))
	if ids, beyond := r.index.UnansweredPosts(); len(ids) != 0 || beyond != 0 {
		t.Errorf("unanswered posts %v and %d beyond, want none", ids, beyond)
	}
}

// A question keeps the ids of its newest MaxUnanswered posts and counts the rest: the count is
// said, never dropped.
func TestUnansweredPostsBeyondTheKeptIDsAreCounted(t *testing.T) {
	r := newQuestionRoom(t, 0)
	q1 := qid('a')
	r.post(q1, coordID, 9000, questionPost(1, goodQuestion, ""))
	const extra = 3
	for i := range MaxUnanswered + extra {
		r.post(eid(100+i), aliceID, int64(8000-i), humanPost("more", threadRel(q1)))
	}
	ids, beyond := r.index.UnansweredPosts()
	if len(ids) != MaxUnanswered || beyond != extra {
		t.Errorf("%d ids and %d beyond, want %d and %d", len(ids), beyond, MaxUnanswered, extra)
	}
}
