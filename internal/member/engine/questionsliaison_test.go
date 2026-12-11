package engine

import (
	"encoding/json"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/exits"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/wire"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// liaisonRoster is sendRoster with this member (agent 1) the liaison beside the coordinator
// (agent 3).
func liaisonRoster(id paths.TeamID) proto.Roster {
	r := sendRoster(id)
	r.Members[agent(id, 1)] = proto.RosterMember{Role: proto.RoleLiaison, HumanText: true}
	return r
}

// liaising is team ops held with this member the liaison, its questions index read in memory with
// Q1 folded as the coordinator's.
func (w *world) liaising(ops paths.TeamID) *fakeTeam {
	w.t.Helper()
	f := w.sendingUnder(ops, w.newStore(ops), liaisonRoster(ops))
	f.q.mu.Lock()
	f.q.idx, f.q.self, f.q.events = proto.NewQuestionIndex(paths.ServerName(ops), 0), agent(ops, 1), map[string]json.RawMessage{}
	f.q.mu.Unlock()
	countQuestion(w.t, f, ops, evID(qOwnEv), agent(ops, 3), startWall)
	return f
}

// Plan 00004 Task 1.5: the liaison's thread verb posts a quiet note in a question's thread. It
// mentions nobody, waits on nobody, and leaves the questions index and the store's questions keys as
// they were: the note is information only (D4).
func TestALiaisonsThreadNoteIsQuietAndTouchesNoIndex(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	f := w.liaising(ops)
	a := w.q(wire.OpThread, wire.ThreadArgs{Q: "Q1", Note: true}, new("The human has been told."))
	if a.d.Error != nil || a.out.kinds() != "sent,question" {
		t.Fatalf("liaison thread = %v, records %s", a.d.Error, a.out.kinds())
	}
	c := sentContent(t, f, 0)
	if c.MsgType != proto.MsgNotice || len(c.mentioned()) != 0 || c.Thread.Wait || c.Rel.EventID != evID(qOwnEv) {
		t.Errorf("a liaison's note = %v", c)
	}
	f.q.mu.Lock()
	q, ok := f.q.idx.Question(1)
	f.q.mu.Unlock()
	if !ok || q.Latest != evID(qOwnEv) {
		t.Errorf("the note was placed on the index: Q1 latest %q, want %q", q.Latest, evID(qOwnEv))
	}
	if st := w.store(ops); st.Outbox.QuestionsUnechoed != nil || st.Questions != nil {
		t.Errorf("the note wrote a questions key: unechoed %v, questions %v", st.Outbox.QuestionsUnechoed, st.Questions)
	}
}

// ...and only that: a liaison's thread post that waits, notifies or ask-human is refused, naming
// the verb's own rule, with nothing sent.
func TestALiaisonsOtherQuestionsVerbsAreRefused(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	f := w.liaising(ops)
	refusedCode(t, "a thread post that waits", firstOf(w.q(wire.OpThread, wire.ThreadArgs{Q: "Q1"}, new("Any view?"))), exits.CodeRole)
	refusedCode(t, "a notifying note", firstOf(w.q(wire.OpThread, wire.ThreadArgs{Q: "Q1", Note: true, Notify: true}, new("x"))), exits.CodeRole)
	refusedCode(t, "questions", firstOf(w.q(wire.OpQuestions, wire.QuestionsArgs{}, nil)), exits.CodeRole)
	refusedCode(t, "close", firstOf(w.q(wire.OpClose, wire.CloseArgs{Qs: []string{"Q1"}}, nil)), exits.CodeRole)
	refusedCode(t, "reopen", firstOf(w.q(wire.OpReopen, wire.ReopenArgs{Q: "Q1"}, nil)), exits.CodeRole)
	if d := firstOf(w.q(wire.OpReply, wire.ReplyArgs{ID: evID(qHumanTopEv)}, new("yes"))); d.Error == nil {
		t.Error("a liaison's reply was accepted")
	}
	refusedCode(t, "ask-human", firstOf(w.q(wire.OpAskHuman, wire.AskArgs{}, new(askBody))), exits.CodeRole)
	refusedCode(t, "a note in no question", firstOf(w.q(wire.OpThread, wire.ThreadArgs{Q: "Q9", Note: true}, new("x"))), exits.CodeNotFound)
	if sent := f.notices.sent(); len(sent) != 0 {
		t.Errorf("a refused verb sent %v", sent)
	}
}
