package proto

import (
	"slices"
	"strings"
	"testing"
)

// The liaison is a roster role: at most one live, never without human text, parked ones free.
// (A liaison with no coordinator is refused at apply, D2; a roster that loses its coordinator
// later stays valid, so the team is not made untrusted by it.)
func TestRosterLiaison(t *testing.T) {
	accepted := map[string]func(r *Roster){
		"one liaison": func(r *Roster) {
			r.Members[workerID] = RosterMember{Role: RoleLiaison, HumanText: true}
		},
		"a parked liaison beside a live one": func(r *Roster) {
			r.Members[workerID] = RosterMember{Role: RoleLiaison, HumanText: true}
			r.Members[parkedID] = RosterMember{Role: RoleLiaison, HumanText: true, Parked: true}
		},
		"a liaison with the coordinator parked": func(r *Roster) {
			r.Members[workerID] = RosterMember{Role: RoleLiaison, HumanText: true}
			r.Members[coordID] = RosterMember{Role: RoleCoordinator, HumanText: true, Parked: true}
		},
	}
	for name, edit := range accepted {
		t.Run("accepts "+name, func(t *testing.T) {
			r := testRoster(t)
			edit(&r)
			if err := r.Validate(testServer, testTeam, mainRoom); err != nil {
				t.Fatalf("Validate refused it: %v", err)
			}
		})
	}
	refused := map[string]func(r *Roster){
		"two liaisons": func(r *Roster) {
			r.Members[workerID] = RosterMember{Role: RoleLiaison, HumanText: true}
			r.Members[lxcWorkerID] = RosterMember{Role: RoleLiaison, HumanText: true}
		},
		"a liaison that refuses human text": func(r *Roster) {
			r.Members[workerID] = RosterMember{Role: RoleLiaison}
		},
		"the probe handle as a liaison": func(r *Roster) {
			r.Members[probeID] = RosterMember{Role: RoleLiaison, HumanText: true}
		},
	}
	for name, edit := range refused {
		t.Run("refuses "+name, func(t *testing.T) {
			r := testRoster(t)
			edit(&r)
			if err := r.Validate(testServer, testTeam, mainRoom); err == nil {
				t.Fatal("Validate accepted it")
			}
		})
	}
}

// A liaison is neither a coordinator nor a worker: nothing that asks for either takes it for one.
func TestALiaisonIsNeitherCoordinatorNorWorker(t *testing.T) {
	r := testRoster(t)
	r.Members[workerID] = RosterMember{Role: RoleLiaison, HumanText: true}
	if id, ok := r.Coordinator(); !ok || id != coordID {
		t.Fatalf("Coordinator() = %q, %v", id, ok)
	}
	if got := r.Sender(workerID, testServer); got == SenderCoordinator || got == SenderWorker {
		t.Fatalf("Sender = %v, a liaison taken for a coordinator or a worker", got)
	}
}

func withLiaison(r Roster) Roster {
	r.Members[workerID] = RosterMember{Role: RoleLiaison, HumanText: true}
	return r
}

// Liaison is the non-parked liaison, as Coordinator is the non-parked coordinator.
func TestRosterLiaisonAccessor(t *testing.T) {
	if id, ok := testRoster(t).Liaison(); ok {
		t.Fatalf("a roster with no liaison named %q", id)
	}
	r := withLiaison(testRoster(t))
	if id, ok := r.Liaison(); !ok || id != workerID {
		t.Fatalf("Liaison() = %q, %v", id, ok)
	}
	r.Members[workerID] = RosterMember{Role: RoleLiaison, HumanText: true, Parked: true}
	if id, ok := r.Liaison(); ok {
		t.Fatalf("a parked liaison named %q", id)
	}
}

// Plan 00004 Task 1.4: the questions room lets the liaison post beside the coordinator and the
// humans, and its topic names the liaison. Every other fact of the room is as it is without one.
func TestTheQuestionsRoomNamesAndEmpowersTheLiaison(t *testing.T) {
	plain := specFor(t, Desired(testServer, testRoster(t), allRooms(), "", ""), PurposeQuestions)
	r := withLiaison(testRoster(t))
	questions := specFor(t, Desired(testServer, r, allRooms(), "", ""), PurposeQuestions)

	coordHandle, _ := Localpart(coordID, testServer)
	liaisonHandle, _ := Localpart(workerID, testServer)
	wantTopic := `{"topic":"Questions the coordinator ` + coordHandle + ` could not answer itself. Answer here; the liaison ` +
		liaisonHandle + ` carries them to the human, and the coordinator reads every message in this room."}`
	if got := string(stateOf(t, questions, "m.room.topic").Compact()); got != wantTopic {
		t.Fatalf("topic %s\nwant %s", got, wantTopic)
	}
	users, ok := stateOf(t, questions, "m.room.power_levels").Get("users")
	if !ok {
		t.Fatal("no users in the power levels")
	}
	var want []string
	for _, id := range sortedUnion([]string{aliceID, coordID, workerID}, nil) {
		want = append(want, `"`+id+`":50`)
	}
	if got := string(users.Compact()); got != "{"+strings.Join(want, ",")+"}" {
		t.Fatalf("users %s", got)
	}
	if err := CheckPowerLevels(stateOf(t, questions, "m.room.power_levels"), testServer); err != nil {
		t.Fatalf("the liaison's power levels break A 6.4: %v", err)
	}
	if !slices.Equal(questions.Members, plain.Members) || !slices.Equal(questions.Invite, plain.Invite) {
		t.Fatalf("members %v invite %v, want those of a team with no liaison", questions.Members, questions.Invite)
	}
	for _, typ := range []string{"m.room.name", "m.room.join_rules", "m.room.history_visibility", "m.room.guest_access"} {
		if !stateOf(t, questions, typ).Equal(stateOf(t, plain, typ)) {
			t.Errorf("%s differs from a team with no liaison", typ)
		}
	}
}

// A parked liaison, and a liaison in a team whose coordinator is parked (the room is closed), change
// nothing about the room.
func TestAParkedLiaisonOrAClosedRoomIsAsWithNone(t *testing.T) {
	plain := specFor(t, Desired(testServer, testRoster(t), allRooms(), "", ""), PurposeQuestions)
	r := testRoster(t)
	r.Members[workerID] = RosterMember{Role: RoleLiaison, HumanText: true, Parked: true}
	parked := specFor(t, Desired(testServer, r, allRooms(), "", ""), PurposeQuestions)
	for _, typ := range []string{"m.room.topic", "m.room.power_levels"} {
		if !stateOf(t, parked, typ).Equal(stateOf(t, plain, typ)) {
			t.Errorf("a parked liaison changed %s", typ)
		}
	}
	closed := withLiaison(testRoster(t))
	closed.Members[coordID] = RosterMember{Role: RoleCoordinator, HumanText: true, Parked: true}
	room := specFor(t, Desired(testServer, closed, allRooms(), "", ""), PurposeQuestions)
	if got := string(stateOf(t, room, "m.room.topic").Compact()); got != `{"topic":"This team has no coordinator now, so only the humans may write in this room."}` {
		t.Fatalf("closed topic %s", got)
	}
	if ev, ok := stateOf(t, room, "m.room.power_levels").Get("events"); !ok || string(ev.Compact()) != `{"m.room.message":50}` {
		t.Fatalf("closed room events %s", ev.Compact())
	}
}

// The liaison reads the questions room, so its sync asks for it once the room is ready, as the
// coordinator's does; a worker's never does.
func TestTheLiaisonSyncsTheQuestionsRoom(t *testing.T) {
	r := withLiaison(testRoster(t))
	with := func(self string, ready bool) bool {
		return strings.Contains(string(SyncFilter(r, anchors(self), ready).Compact()), r.Rooms.Questions)
	}
	if !with(workerID, true) {
		t.Error("the liaison's filter lacks the questions room once it is ready")
	}
	if with(workerID, false) {
		t.Error("the liaison's filter has the questions room before it is ready")
	}
	if !with(coordID, true) || with(lxcWorkerID, true) {
		t.Error("the coordinator syncs the questions room and a worker does not")
	}
}

// Plan 00004 Task 3.1: a progress update is built from the reports room, so the liaison, and only
// the liaison, syncs it, once the side rooms are ready; every other seat's filter has no reports
// room, so a team with no liaison filters byte for byte as before.
func TestOnlyTheLiaisonSyncsTheReportsRoom(t *testing.T) {
	r := withLiaison(testRoster(t))
	with := func(r Roster, self string, ready bool) bool {
		return strings.Contains(string(SyncFilter(r, anchors(self), ready).Compact()), r.Rooms.Reports)
	}
	if !with(r, workerID, true) {
		t.Error("the liaison's filter lacks the reports room once the side rooms are ready")
	}
	if with(r, workerID, false) {
		t.Error("the liaison's filter has the reports room before the side rooms are ready")
	}
	if with(r, coordID, true) || with(r, lxcWorkerID, true) {
		t.Error("a coordinator's or a worker's filter has the reports room")
	}
	if with(testRoster(t), workerID, true) {
		t.Error("a team with no liaison syncs the reports room")
	}
}

// Plan 00004 Task 1.5: the liaison is a sender class of its own, the sender-class table lets it
// send none of the ping verbs, and the questions-room verbs it may use are the next task's.
func TestALiaisonIsASenderClassOfItsOwn(t *testing.T) {
	r := withLiaison(testRoster(t))
	if got := r.Sender(workerID, testServer); got != SenderLiaison {
		t.Fatalf("Sender(liaison) = %v, want SenderLiaison", got)
	}
	r.Members[workerID] = RosterMember{Role: RoleLiaison, HumanText: true, Parked: true}
	if got := r.Sender(workerID, testServer); got != SenderNone {
		t.Fatalf("Sender(parked liaison) = %v, want none", got)
	}
}

func TestNoPingVerbIsSentByALiaison(t *testing.T) {
	for verb, rule := range Verbs {
		if rule.SentBy(SenderLiaison) {
			t.Errorf("verb %q may be sent by a liaison", verb)
		}
	}
}

// Every agent verb from a liaison is refused on send, for the reason a non-member is: it is not an
// active agent member of the team.
func TestAnAgentVerbFromALiaisonIsRefusedOnSend(t *testing.T) {
	c := composer(t, workerID)
	c.Roster = withLiaison(c.Roster)
	_, err := c.Ping(Ping{Verb: "review", To: []string{coordID}, Ref: commitRef}, "", "review")
	refusedWith(t, "ping", err, ReasonSender)
	_, err = c.Text(Text{To: []string{coordID}, Text: "hello"}, "", "hello")
	refusedWith(t, "text", err, ReasonSender)
	_, err = c.Report("a report")
	refusedWith(t, "report", err, ReasonSender)
	_, err = c.Question(QuestionPost{Text: goodQuestion})
	refusedWith(t, "question", err, ReasonSender)
}

// ...and dropped on receipt: a liaison's ping or text in the main room is dropped `sender`.
func TestAnAgentVerbFromALiaisonIsDroppedOnReceipt(t *testing.T) {
	j := judge(t, coordID, PurposeMain)
	j.Roster = withLiaison(j.Roster)
	for name, content := range map[string]string{
		"ping": pingContent("review", []string{coordID}, commitRef, ""),
		"text": textContent([]string{coordID}, ""),
	} {
		v := j.Judge(mustParse(t, event(workerID, 0, content)))
		if v.Outcome != Drop || v.Reason != ReasonSender {
			t.Errorf("%s from a liaison: %v %q, want a drop for sender", name, v.Outcome, v.Reason)
		}
	}
}

// Plan 00004 Task 2.1: a coordinator's question may be handed off to the active liaison. The
// question is posted as it is, and carries the liaison it was handed to; with no active liaison the
// hand-off is refused with the reason, and a question that is not a hand-off carries no such field.
func TestAQuestionIsHandedToTheActiveLiaison(t *testing.T) {
	c := composer(t, coordID)
	c.Roster = withLiaison(c.Roster)
	out := mustSend(t)(c.Question(QuestionPost{Text: goodQuestion, Handoff: true}))
	if at(t, out.Content, "body").Str() != "Q1 "+goodQuestion {
		t.Errorf("a hand-off rewords the question: %s", out.Content.Compact())
	}
	got := mustDecode(t, QuestionKeys, string(out.Content.Compact()))
	if got.Question.Handoff != workerID {
		t.Errorf("hand-off = %q, want the liaison %q", got.Question.Handoff, workerID)
	}
	plain := mustSend(t)(c.Question(QuestionPost{Text: goodQuestion}))
	if got := mustDecode(t, QuestionKeys, string(plain.Content.Compact())); got.Question.Handoff != "" {
		t.Errorf("a question that is no hand-off names %q", got.Question.Handoff)
	}
}

func TestAHandoffWithNoActiveLiaisonIsRefused(t *testing.T) {
	c := composer(t, coordID)
	_, err := c.Question(QuestionPost{Text: goodQuestion, Handoff: true})
	refusedWith(t, "no liaison", err, ReasonTarget)
	c.Roster = withLiaison(c.Roster)
	c.Roster.Members[workerID] = RosterMember{Role: RoleLiaison, HumanText: true, Parked: true}
	_, err = c.Question(QuestionPost{Text: goodQuestion, Handoff: true})
	refusedWith(t, "a parked liaison", err, ReasonTarget)
}

// Plan 00004 Task 2.3, D4: what a liaison posts in the questions room never reaches the coordinator
// as a human's word. The coordinator reads humans there and drops the liaison, so a paraphrase of
// an answer carries no authority; the human's own post does.
func TestTheCoordinatorDropsALiaisonsQuestionsPost(t *testing.T) {
	j := judge(t, coordID, PurposeQuestions)
	j.Roster = withLiaison(j.Roster)
	post := humanPost("Yes, use MIT.", "")
	v := j.Judge(mustParse(t, event(workerID, 0, post)))
	if v.Outcome != Drop || v.Reason != ReasonSender {
		t.Errorf("a liaison's post in questions: %v %q, want a drop for sender", v.Outcome, v.Reason)
	}
	v = j.Judge(mustParse(t, event(aliceID, 0, post)))
	if v.Outcome != Deliver {
		t.Errorf("a human's post in questions: %v %q, want it delivered", v.Outcome, v.Reason)
	}
}

// The notice of a member added as the liaison names the role `liaison`: it decodes, and it renders
// as the entry's reason, as the coordinator's and the worker's do.
func TestAnAddedLiaisonNoticeDecodesAndRenders(t *testing.T) {
	c := mustDecode(t, AdminMainKeys, `{"body":"x","teamchat.notice":{"v":1,"event":"added","subject":"`+workerID+`","role":"liaison","to":["`+aliceID+`"]}}`)
	if c.Notice.Role != RoleLiaison {
		t.Fatalf("notice role = %q, want %q", c.Notice.Role, RoleLiaison)
	}
	e := noticeEntry(EventAdded)
	e.Reason = RoleLiaison
	if got := mustLines(t, e)[9]; got != "reason: liaison" {
		t.Errorf("added liaison reason line = %q", got)
	}
}
