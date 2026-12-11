package teamsync

import (
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/team"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// closedOf is whether the index holds Q<n> closed, which a placed closing post would make it.
func closedOf(t *testing.T, idx *proto.QuestionIndex, n int64) bool {
	t.Helper()
	q, ok := idx.Question(n)
	if !ok {
		t.Fatalf("the index holds no Q%d", n)
	}
	return q.Closed
}

// Plan 00004 Task 1.5: a liaison composes its quiet note under the same hold as the coordinator, once
// its index is at the head, but a post of its own is placed on no index: the live index, which only
// the room's events change, is as it was, and the view the compose returns is a copy of it.
func TestALiaisonsComposePlacesNothingOnItsIndex(t *testing.T) {
	w := newWorld(t)
	w.inQuestions(alice, false)
	w.inQuestions(coord, false)
	q := w.adminQuestion(3)
	w.clk.StepWall(1000)
	w.asLiaison()
	tm := w.newTeam(withIndexBuilder())
	b := watchBuilds(tm)
	w.startTeam(tm)
	b.ended(t)
	waitIndex(t, tm, func(idx *proto.QuestionIndex) bool {
		_, asked := idx.Question(3)
		return asked
	})
	// A placed closing post would show as Q3 closed.
	thread := proto.PlacedThread{N: 3, ReplyTo: q, Close: true}
	placement := team.Placement{Txn: "tc0123456789abcdef0123456789abcdef", Thread: &thread}
	ran := 0
	view, err := tm.Questions(t.Context(), func(v team.QuestionsView) ([]team.Placement, error) {
		ran++
		if closedOf(t, v.Index, 3) {
			t.Error("the compose's view holds Q3 closed")
		}
		return []team.Placement{placement}, nil
	})
	if err != nil || ran != 1 {
		t.Fatalf("compose ran %d times, error %v", ran, err)
	}
	if closedOf(t, tm.qget().idx, 3) {
		t.Error("a liaison's post was placed on its live index: Q3 is closed")
	}
	if closedOf(t, view.Index, 3) {
		t.Error("the returned view holds the placement: Q3 is closed")
	}
}
