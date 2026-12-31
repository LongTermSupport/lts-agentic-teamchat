package engine

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/exits"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/records"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/wire"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// foldSent folds the i-th content the fake homeserver was sent into the coordinator's questions
// index as event id from sender at ts, as the team's sync would echo it.
func foldSent(t *testing.T, f *fakeTeam, i int, id, sender string, ts int64) {
	t.Helper()
	f.notices.mu.Lock()
	raw := f.notices.contents[i]
	f.notices.mu.Unlock()
	v, err := proto.Parse(raw)
	check(t, err)
	dc, reason := proto.DecodeContent(v, proto.QuestionKeys)
	if reason != "" {
		t.Fatal(reason)
	}
	f.q.mu.Lock()
	defer f.q.mu.Unlock()
	ev := proto.Event{ID: id, Type: proto.MessageType, Sender: sender, OriginTs: ts}
	if !f.q.idx.Feed(proto.Verdict{Outcome: proto.Index, Event: ev, Content: dc}) {
		t.Fatalf("the echo of send %d was not folded", i)
	}
}

// Issue 148, D10: the liaison counts as active when it is not parked and is present, by the
// homeserver's presence of its account: online, or last active within the roster's liaison_offline_s.
// One that is offline longer, or has no presence recorded, is absent: ask-human does not hand to it
// and --direct is open. A presence that cannot be read is a failure of the verb, nothing is sent.
func TestALiaisonThatIsAbsentIsNotHandedTo(t *testing.T) {
	away := 2 * time.Duration(proto.DefaultLimits().LiaisonOfflineS) * time.Second
	near := 5 * time.Second
	for _, c := range []struct {
		name       string
		presence   string // "" for none recorded
		lastActive *time.Duration
		readErr    error
		handed     bool
	}{
		{"online", "online", nil, nil, true},
		{"offline a moment ago", "offline", &near, nil, true},
		{"unavailable a moment ago", "unavailable", &near, nil, true},
		{"offline long ago", "offline", &away, nil, false},
		{"unavailable long ago", "unavailable", &away, nil, false},
		{"offline with no last activity", "offline", nil, nil, false},
		{"no presence recorded", "", nil, nil, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld(t, state.DeliverySocket)
			ops := tid(t, "ops")
			liaison := agent(ops, 4)
			r := coordinatorRoster(ops)
			r.Members[liaison] = proto.RosterMember{Role: proto.RoleLiaison, HumanText: true}
			f := w.coordinatingUnder(ops, w.newStore(ops), r)
			if c.presence != "" {
				f.notices.setPresence(map[string]string{liaison: c.presence}, c.readErr)
			}
			if c.lastActive != nil {
				f.notices.setLastActive(map[string]time.Duration{liaison: *c.lastActive})
			}
			a := w.q(wire.OpAskHuman, wire.AskArgs{}, new(askBody))
			if a.d.Error != nil {
				t.Fatalf("%s: ask-human = %v", c.name, a.d.Error)
			}
			got := sentContent(t, f, 0).Question.Handoff
			if (got == liaison) != c.handed || (got != "" && got != liaison) {
				t.Errorf("%s: the question's hand-off = %q, handed over want %v", c.name, got, c.handed)
			}
			direct := w.q(wire.OpAskHuman, wire.AskArgs{Direct: true}, new(strings.Replace(askBody, "MIT or CC-BY?", "Apache or MIT?", 1)))
			if c.handed {
				refusedCode(t, c.name+": --direct", firstOf(direct), exits.CodeTarget)
			} else if direct.d.Error != nil {
				t.Errorf("%s: --direct = %v", c.name, direct.d.Error)
			}
		})
	}
}

// A presence the homeserver does not answer is no verdict on the liaison: the verb fails by name
// and posts nothing, never guesses the liaison present or absent.
func TestAnUnreadablePresenceFailsAskHuman(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	liaison := agent(ops, 4)
	r := coordinatorRoster(ops)
	r.Members[liaison] = proto.RosterMember{Role: proto.RoleLiaison, HumanText: true}
	f := w.coordinatingUnder(ops, w.newStore(ops), r)
	f.notices.setPresence(map[string]string{liaison: "online"}, errors.New("homeserver down"))
	refusedCode(t, "ask-human, presence unread", firstOf(w.q(wire.OpAskHuman, wire.AskArgs{}, new(askBody))), exits.CodeUnreachable)
	f.notices.mu.Lock()
	sent := len(f.notices.contents)
	f.notices.mu.Unlock()
	if sent != 0 {
		t.Errorf("%d contents were sent after a presence that could not be read", sent)
	}
}

// Plan 00004 Task 5.3, the coordinator's half over the fakes and the fake clock: with an active
// liaison ask-human hands the question over and --direct is refused; a human's answer in the
// question's thread reaches the coordinator as the human's own post; the liaison going absent
// opens --direct, and so does the hand-off timeout with the liaison present. The liaison's own
// post is Task 1.5's test and its relay of nothing but information is D4.
func TestAHandedOffQuestionIsAnsweredThenDirectOpens(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	coordinator, liaison := agent(ops, 1), agent(ops, 4)
	r := coordinatorRoster(ops)
	r.Members[liaison] = proto.RosterMember{Role: proto.RoleLiaison, HumanText: true}
	f := w.coordinatingUnder(ops, w.newStore(ops), r)
	f.notices.setPresence(map[string]string{liaison: "online"}, nil)
	other := func(what string) *string {
		return new(strings.Replace(askBody, "MIT or CC-BY?", what, 1))
	}

	// The coordinator asks; with an active liaison the question is handed over by default.
	a := w.q(wire.OpAskHuman, wire.AskArgs{}, new(askBody))
	if a.d.Error != nil {
		t.Fatalf("ask-human = %v", a.d.Error)
	}
	if got := sentContent(t, f, 0).Question.Handoff; got != liaison {
		t.Fatalf("the question's hand-off = %q, want the liaison %q", got, liaison)
	}
	root := *recordsOf[records.Sent](a)[0].ID
	foldSent(t, f, 0, root, coordinator, w.clk.WallMS())

	// --direct is refused while the liaison is active and the question is inside the timeout.
	refusedCode(t, "--direct inside the timeout", firstOf(w.q(wire.OpAskHuman, wire.AskArgs{Direct: true}, other("Apache or MIT?"))), exits.CodeTarget)

	// The human answers in the question's thread; the coordinator reads it as the human's post.
	humanPost(t, f, ops, evID(qHumanThreadEv), "MIT", root, w.clk.WallMS())
	l := w.q(wire.OpQuestions, wire.QuestionsArgs{}, nil)
	if l.d.Error != nil {
		t.Fatalf("questions = %v", l.d.Error)
	}
	qs := recordsOf[records.Question](l)
	if len(qs) != 1 || len(qs[0].Unanswered) != 1 || qs[0].Unanswered[0] != evID(qHumanThreadEv) {
		t.Fatalf("questions = %+v, want Q1 with the human's answer unanswered", qs)
	}

	// The liaison goes absent: --direct opens, and the question it posts carries no hand-off.
	r.Members[liaison] = proto.RosterMember{Role: proto.RoleLiaison, HumanText: true, Parked: true}
	f.notices.set(r)
	direct := w.q(wire.OpAskHuman, wire.AskArgs{Direct: true}, other("Apache or MIT?"))
	if direct.d.Error != nil {
		t.Fatalf("--direct with the liaison absent = %v", direct.d.Error)
	}
	if got := sentContent(t, f, 2).Question.Handoff; got != "" {
		t.Errorf("a direct question names the hand-off %q", got)
	}
	foldSent(t, f, 2, *recordsOf[records.Sent](direct)[0].ID, coordinator, w.clk.WallMS())

	// The liaison is back and a new question is handed over and left unanswered; once it has
	// waited the roster's hand-off timeout, --direct opens with the liaison present as well. Only
	// an unanswered question counts as waiting, so the human-answered first one does not.
	r.Members[liaison] = proto.RosterMember{Role: proto.RoleLiaison, HumanText: true}
	f.notices.set(r)
	third := w.q(wire.OpAskHuman, wire.AskArgs{}, other("BSD or MIT?"))
	if third.d.Error != nil {
		t.Fatalf("the third question = %v", third.d.Error)
	}
	foldSent(t, f, 4, *recordsOf[records.Sent](third)[0].ID, coordinator, w.clk.WallMS())
	refusedCode(t, "--direct again inside the timeout", firstOf(w.q(wire.OpAskHuman, wire.AskArgs{Direct: true}, other("GPL or MIT?"))), exits.CodeTarget)
	w.clk.Advance(time.Duration(proto.DefaultLimits().LiaisonHandoffS) * time.Second)
	if d := w.q(wire.OpAskHuman, wire.AskArgs{Direct: true}, other("GPL or MIT?")); d.d.Error != nil {
		t.Fatalf("--direct after the hand-off timeout = %v", d.d.Error)
	}
}
