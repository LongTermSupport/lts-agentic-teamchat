package engine

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/exits"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/wire"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// Issue 212: the list of what waits can be one notifying post in a standing question's thread,
// and it never lists that standing question.
func TestDigestIntoAThreadPostsOneNotifyingListWithoutThatThread(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	f := w.coordinating(ops)
	waitingQuestions(t, w, f, ops, 3)
	d := w.q(wire.OpQuestions, wire.QuestionsArgs{Digest: true, Thread: new("Q3")}, nil)
	if d.d.Error != nil || d.out.kinds() != "sent" {
		t.Fatalf("--digest --thread = %v, records %s", d.d.Error, d.out.kinds())
	}
	got := sentContent(t, f, 0)
	if got.Rel.RelType != "m.thread" || got.Rel.EventID != evID(qOwnEv+200) || got.MsgType != proto.MsgText || len(got.mentioned()) == 0 {
		t.Errorf("the list = %+v, want a notifying post in Q3's thread", got)
	}
	if !strings.Contains(got.Body, "Waiting on you: 2 questions") || !strings.Contains(got.Body, "Q1 (") || !strings.Contains(got.Body, "Q2 (") || strings.Contains(got.Body, "Q3 (") {
		t.Errorf("the list's body = %q", got.Body)
	}
}

func TestDigestIntoAThreadPostsNothingWhenOnlyThatThreadWaits(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	f := w.coordinating(ops)
	waitingQuestions(t, w, f, ops, 1)
	d := w.q(wire.OpQuestions, wire.QuestionsArgs{Digest: true, Thread: new("Q1")}, nil)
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
		"a closed one":     {"Q1", exits.CodeUsage},
		"not a name":       {"nine", exits.CodeUsage},
	} {
		w := newWorld(t, state.DeliverySocket)
		ops := tid(t, "ops")
		f := w.coordinating(ops)
		waitingQuestions(t, w, f, ops, 2)
		threadFold(t, f, ops, proto.ThreadPost{N: 1, Close: true, Note: true, Text: "Q1 closed."}, evID(qOwnEv+5), w.clk.WallMS())
		refusedCode(t, name, w.q(wire.OpQuestions, wire.QuestionsArgs{Digest: true, Thread: &c.thread}, nil).d, c.code)
		if n := len(f.notices.sent()); n != 0 {
			t.Errorf("%s: %d sends", name, n)
		}
	}
}

func TestAThreadWithoutTheDigestIsRefused(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	f := w.coordinating(ops)
	waitingQuestions(t, w, f, ops, 1)
	refusedCode(t, "--thread alone", firstOf(w.q(wire.OpQuestions, wire.QuestionsArgs{Thread: new("Q1")}, nil)), exits.CodeUsage)
}
