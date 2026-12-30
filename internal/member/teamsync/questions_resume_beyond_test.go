package teamsync

import (
	"fmt"
	"slices"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// Plan 00002 Task 4.2 (issue 154): the questions index names the oldest MaxUnanswered unanswered
// posts of a question and only counts the rest, so a promotion that took the named ones alone
// dropped the newest posts, those most likely to be waiting for an answer, with nothing but a log
// line. A seat promoted on a team that declares a standby is given every one of them.
func TestAPromotedStandbyIsGivenTheUnansweredPostsBeyondTheIndexsNames(t *testing.T) {
	w := newWorld(t)
	w.inQuestions(alice, false)
	question := w.askedFor(1)
	var posts []string
	for i := range proto.MaxUnanswered + 5 {
		posts = append(posts, w.sayIn(w.qroom(), alice, reply(fmt.Sprintf("a human post %d", i), question)))
	}
	w.clk.StepWall(1000)
	tm := w.newTeam(withIndexBuilder())
	b := watchBuilds(tm)
	r := w.startTeam(tm)
	w.batch()
	r.poll(t)
	w.invited(me)
	w.promoteStandby(me)
	r.poll(t)
	b.ended(t)
	got := w.pendingIDs()
	for i, id := range posts {
		if !slices.Contains(got, id) {
			t.Errorf("post %d of %d on the question, %s, is not an item after the promotion; %d items", i+1, len(posts), id, len(got))
		}
	}
}
