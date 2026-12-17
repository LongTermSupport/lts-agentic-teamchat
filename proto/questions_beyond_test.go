package proto

import (
	"slices"
	"testing"
)

// Plan 00002 Task 4.2: the questions that count more unanswered posts than they name are listed
// with the last post each names, which a reader of the room needs to find the rest.
func TestQuestionIndexListsTheQuestionsThatCountMoreThanTheyName(t *testing.T) {
	ix := NewQuestionIndex(testServer, 0)
	askAgent(ix, 1)
	askAgent(ix, 2)
	for i := range 20 {
		ix.Attach(humanEvent(eid(100+i), aliceID, int64(i)), Human{Body: "Q1 more"})
	}
	for i := range 3 {
		ix.Attach(humanEvent(eid(200+i), aliceID, int64(30+i)), Human{Body: "Q2 more"})
	}
	got := ix.UnansweredBeyond()
	want := []BeyondQuestion{{N: 1, Last: eid(115), More: 4}}
	if !slices.Equal(got, want) {
		t.Errorf("UnansweredBeyond = %+v, want %+v", got, want)
	}
}
