package teamsync

import (
	"fmt"
	"slices"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/team"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/testwait"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// Plan 00004 Phase 6: the liaison stands to the questions room as a reader. It joins and verifies
// the room as the coordinator does, builds its index in memory, folds the room's posts into it, and
// writes nothing of the room to the store.

// asLiaison makes the member under test the team's liaison, as the admin does: its roster role
// changed, its human text on.
func (w *world) asLiaison() {
	w.t.Helper()
	r := w.readRoster()
	m := r.Members[user(me)]
	m.Role, m.HumanText = proto.RoleLiaison, true
	r.Members[user(me)] = m
	w.writeRoster(r)
}

// waitIndex waits until the live index of the questions room is one ok holds for.
func waitIndex(t *testing.T, tm *Team, ok func(*proto.QuestionIndex) bool) {
	t.Helper()
	for {
		q, changed := tm.qwatch()
		if q.idx != nil && ok(q.idx) {
			return
		}
		select {
		case <-changed:
		case <-testwait.Done(t):
			t.Fatal("the live index never became what the test waits for")
		}
	}
}

// questionsWrites are the batches the engine was given that hold anything of the questions room.
func (w *world) questionsWrites() []team.Batch {
	w.t.Helper()
	var out []team.Batch
	for {
		select {
		case b := <-w.eng.batches:
			if b.Questions != nil || len(b.QuestionsFolded) > 0 || b.DropQuestions || b.Handover || len(questionsItems(b)) > 0 {
				out = append(out, b)
			}
		default:
			return out
		}
	}
}

// A liaison joins the room by the roster's id, begins a read-only build with no stored key, and
// takes the room into its filter, with the reports room beside it, once the index is at the head.
func TestALiaisonJoinsTheQuestionsRoomAndBuildsItReadOnly(t *testing.T) {
	w := newWorld(t)
	w.asLiaison()
	fb := &fakeBuilder{}
	tm := w.newTeam(withBuilder(fb))
	filters := filtersOf(tm)
	r := w.startTeam(tm)
	w.batch()
	r.poll(t)
	if n := w.joinsOf(w.qroom()); n != 1 {
		t.Errorf("%d joins of the questions room, want 1", n)
	}
	jobs := fb.jobsReach(t, 1)
	if len(jobs) != 1 || jobs[0].Key != nil || !jobs[0].ReadOnly || jobs[0].RoomID != w.qroom() {
		t.Errorf("builder jobs %+v: a liaison builds from the room's start and writes no key", jobs)
	}
	if st := tm.QuestionsStatus(); st.State != team.QuestionsBuilding {
		t.Errorf("status %+v, want building", st)
	}
	idx, last := atHead(w.main)
	tm.IndexAtHead(idx, last)
	for ready := w.filterFor(true); nextFilter(t, filters) != ready; {
		continue
	}
	if st := tm.QuestionsStatus(); st.State != team.QuestionsReady {
		t.Errorf("status %+v, want ready", st)
	}
	if got := w.questionsWrites(); len(got) > 0 {
		t.Errorf("%d writes of the questions room, first %+v", len(got), got[0])
	}
	if st := w.storeNow(); holdsQuestions(st) {
		t.Errorf("the store holds questions state %+v: a liaison reads and never writes", st)
	}
}

// The liaison's own builder reads the room back to its start and forward to the head into memory,
// the sync folds a later post, and nothing of the room reaches the store: no key, no folded id, no
// ready line, no item.
func TestALiaisonsBuildAndFoldWriteNoIndex(t *testing.T) {
	w := newWorld(t)
	w.inQuestions(alice, false)
	w.inQuestions(coord, false)
	q := w.adminQuestion(3)
	early := w.sayIn(w.qroom(), alice, inThread("port 8080, I think", q))
	w.clk.StepWall(1000)
	w.asLiaison()
	tm := w.newTeam(withIndexBuilder())
	b := watchBuilds(tm)
	r := w.startTeam(tm)
	b.ended(t)
	waitIndex(t, tm, func(idx *proto.QuestionIndex) bool {
		_, asked := idx.Question(3)
		_, attached := idx.Attachment(early)
		return asked && attached
	})
	if st := tm.QuestionsStatus(); st.State != team.QuestionsReady {
		t.Fatalf("status %+v after the build, want ready", st)
	}
	r.poll(t)
	w.clk.Advance(2000)
	late := w.sayIn(w.qroom(), alice, inThread("or 8443", q))
	waitIndex(t, tm, func(idx *proto.QuestionIndex) bool {
		_, attached := idx.Attachment(late)
		return attached
	})
	if k := w.storeNow().Questions; k != nil {
		t.Errorf("the store holds the questions key %+v: a liaison reads and never writes the index", k)
	}
	if got := w.questionsWrites(); len(got) > 0 {
		t.Errorf("%d writes of the questions room, first %+v", len(got), got[0])
	}
}

// An admin redaction the liaison's fold meets begins the build again, in memory too: the room
// leaves the filter until it is at the head, and the job carries no key.
func TestALiaisonRebuildsInMemoryAfterARedaction(t *testing.T) {
	w := newWorld(t)
	w.inQuestions(alice, false)
	w.asLiaison()
	fb := &fakeBuilder{}
	tm := w.newTeam(withBuilder(fb))
	filters := filtersOf(tm)
	r := w.startTeam(tm)
	w.batch()
	r.poll(t)
	idx, last := atHead(w.main)
	tm.IndexAtHead(idx, last)
	for ready := w.filterFor(true); nextFilter(t, filters) != ready; {
		continue
	}
	w.clk.Advance(2000)
	post := w.sayIn(w.qroom(), alice, map[string]any{"msgtype": "m.text", "body": "the key is hunter2"})
	waitIndex(t, tm, func(idx *proto.QuestionIndex) bool {
		return slices.ContainsFunc(idx.Unattached(), func(u proto.UnattachedPost) bool { return u.ID == post })
	})
	jobs := len(fb.jobs())
	if _, err := w.admin().Redact(t.Context(), w.qroom(), post, "", "secret"); err != nil {
		t.Fatal(err)
	}
	got := fb.jobsReach(t, jobs+1)[jobs:]
	if len(got) != 1 || got[0].Key != nil || !got[0].ReadOnly {
		t.Fatalf("jobs begun after the redaction %+v, want one read-only build with no key", got)
	}
	if st := tm.QuestionsStatus(); st.State != team.QuestionsBuilding {
		t.Errorf("status %+v after the redaction, want building", st)
	}
	if got := w.questionsWrites(); len(got) > 0 {
		t.Errorf("%d writes of the questions room, first %+v", len(got), got[0])
	}
}

// A seat that stops being the liaison leaves the room: the build is stopped and the status is
// cleared, and the store is not written to drop an index it never held.
func TestALiaisonDemotedLeavesTheRoomWithNoWrite(t *testing.T) {
	w := newWorld(t)
	w.asLiaison()
	fb := &fakeBuilder{}
	tm := w.newTeam(withBuilder(fb))
	r := w.startTeam(tm)
	w.batch()
	r.poll(t)
	rost := w.readRoster()
	m := rost.Members[user(me)]
	m.Role = proto.RoleWorker
	rost.Members[user(me)] = m
	w.writeRoster(rost)
	r.poll(t)
	waitStatus(t, tm, team.QuestionsHealth{})
	if fb.stopped() == 0 {
		t.Error("the build was not stopped")
	}
	if got := w.questionsWrites(); len(got) > 0 {
		t.Errorf("a demoted liaison wrote %+v", got[0])
	}
}

// A seat that becomes the liaison across a restart owns no questions store: what an earlier
// coordinator tenure left is dropped in the first write, as a worker's would be, and its pending
// items are never delivered to the liaison.
func TestALiaisonStartedOverACoordinatorsStoreDropsIt(t *testing.T) {
	w := newWorld(t)
	idx := proto.NewQuestionIndex(server, 0).State()
	_, err := w.eng.Load(w.team, user(me))
	check(t, err)
	w.eng.withStore(func(s *state.Store) {
		s.Questions = &proto.QuestionsState{Index: &idx}
		s.Pending = append(s.Pending, state.Pending{ID: "$stale", Room: proto.PurposeQuestions})
	})
	w.asLiaison()
	w.startTeam(w.newTeam(withBuilder(&fakeBuilder{})))
	if b := w.batch(); !b.DropQuestions {
		t.Fatalf("first write %+v: the coordinator's store is not dropped", b)
	}
	if st := w.storeNow(); st.Questions != nil || slices.ContainsFunc(st.Pending, state.Pending.OfQuestionsSync) {
		t.Errorf("the store still holds the earlier tenure's questions state: %+v", st)
	}
}

// A redaction the liaison's backward read meets after the build began builds again in memory, so
// the redacted post is in no attachment of the index it hands over and nothing is written.
func TestALiaisonsBuildRebuildsAfterARedactionInTheHistoryRead(t *testing.T) {
	w := newWorld(t)
	w.inQuestions(alice, false)
	w.inQuestions(coord, false)
	posts := w.seed(w.qroom(), 3)
	w.clk.StepWall(1000)
	w.asLiaison()
	g := w.gateQuestions()
	tm := w.newTeam(withIndexBuilder())
	b := watchBuilds(tm)
	r := w.startTeam(tm)
	r.poll(t)
	for page := range 2 {
		w.heldWithin(t, g, fmt.Sprintf("the backward read's request %d", page+1))
		g.Pass()
	}
	w.heldWithin(t, g, "the backward read's request held for the redaction")
	if _, err := w.admin().Redact(t.Context(), w.qroom(), posts[1], "", "secret"); err != nil {
		t.Fatal(err)
	}
	g.Open()
	w.endedWithin(t, b, "the build's end after the redaction")
	waitIndex(t, tm, func(idx *proto.QuestionIndex) bool {
		_, last := idx.Attachment(posts[2])
		return last
	})
	idx := tm.qget().idx
	if _, ok := idx.Attachment(posts[1]); ok {
		t.Error("the redacted post is still in the liaison's index")
	}
	if n := w.log.count("built again"); n < 1 {
		t.Errorf("%d rebuilds for one redaction, want one", n)
	}
	if got := w.questionsWrites(); len(got) > 0 {
		t.Errorf("%d writes of the questions room, first %+v", len(got), got[0])
	}
}

// waitStatus waits until the questions room's status is want.
func waitStatus(t *testing.T, tm *Team, want team.QuestionsHealth) {
	t.Helper()
	for {
		q, changed := tm.qwatch()
		if q.status(tm.cfg.Clock.Boot()) == want {
			return
		}
		select {
		case <-changed:
		case <-testwait.Done(t):
			t.Fatalf("the status never became %+v", want)
		}
	}
}
