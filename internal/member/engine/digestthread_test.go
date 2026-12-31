package engine

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/exits"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/wire"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// standing closes question n, the one a list is posted under.
func standing(t *testing.T, w *world, f *fakeTeam, ops paths.TeamID, n int64) string {
	t.Helper()
	threadFold(t, f, ops, proto.ThreadPost{N: n, Close: true, Note: true, Text: "Closed: the list goes here."}, evID(qOwnEv+5), w.clk.WallMS())
	return proto.QuestionName(int(n))
}

// Issue 212: the list of what waits is one notifying post in a closed question's thread, one post
// even where reports would be numbered parts, and it makes nothing wait.
func TestDigestIntoAThreadPostsOneNotifyingList(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	f := w.coordinating(ops)
	waitingQuestions(t, w, f, ops, 12)
	name := standing(t, w, f, ops, 12)
	d := w.q(wire.OpQuestions, wire.QuestionsArgs{Digest: true, Thread: &name}, nil)
	if d.d.Error != nil || d.out.kinds() != "sent" {
		t.Fatalf("--digest --thread = %v, records %s", d.d.Error, d.out.kinds())
	}
	got := sentContent(t, f, 0)
	if got.Rel.RelType != "m.thread" || got.Rel.EventID != evID(qOwnEv+1100) || got.MsgType != proto.MsgText || len(got.mentioned()) == 0 {
		t.Errorf("the list = %+v, want a notifying post in Q12's thread", got)
	}
	if !strings.Contains(got.Body, "Waiting on you: 11 questions**") || strings.Contains(got.Body, "Q12 (") || len(got.Body) <= proto.MaxReportBody {
		t.Errorf("the list's body = %q", got.Body)
	}
	f.notices.mu.Lock()
	raw := string(f.notices.contents[0])
	f.notices.mu.Unlock()
	if strings.Contains(raw, `"wait"`) {
		t.Errorf("the list waits on the humans: %s", raw)
	}
}

func TestDigestIntoAThreadPostsNothingWhenNothingWaits(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	f := w.coordinating(ops)
	waitingQuestions(t, w, f, ops, 1)
	name := standing(t, w, f, ops, 1)
	d := w.q(wire.OpQuestions, wire.QuestionsArgs{Digest: true, Thread: &name}, nil)
	if d.d.Error != nil || len(f.notices.sent()) != 0 {
		t.Fatalf("--digest --thread = %v, %d sends", d.d.Error, len(f.notices.sent()))
	}
}

func TestDigestIntoAThreadRefusesAThreadThatCannotTakeIt(t *testing.T) {
	for name, c := range map[string]struct {
		thread string
		code   string
	}{
		"no such question": {"Q9", exits.CodeNotFound},
		"an open one":      {"Q1", exits.CodeUsage},
		"not a name":       {"nine", exits.CodeUsage},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t, state.DeliverySocket)
			ops := tid(t, "ops")
			f := w.coordinating(ops)
			waitingQuestions(t, w, f, ops, 2)
			refusedCode(t, name, w.q(wire.OpQuestions, wire.QuestionsArgs{Digest: true, Thread: &c.thread}, nil).d, c.code)
			if n := len(f.notices.sent()); n != 0 {
				t.Errorf("%s: %d sends", name, n)
			}
		})
	}
}

func TestAThreadWithoutTheDigestIsRefused(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	f := w.coordinating(ops)
	waitingQuestions(t, w, f, ops, 1)
	refusedCode(t, "--thread alone", firstOf(w.q(wire.OpQuestions, wire.QuestionsArgs{Thread: new("Q1")}, nil)), exits.CodeUsage)
}
