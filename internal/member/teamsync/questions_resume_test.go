package teamsync

import (
	"slices"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// promoteStandby is promote with the roster declaring local the coordinator's standby, as a team
// that stands in for its coordinator does.
func (w *world) promoteStandby(local string) {
	w.t.Helper()
	r := w.readRoster()
	members := map[string]proto.RosterMember{}
	for id, m := range r.Members {
		if m.Role == proto.RoleCoordinator {
			m.Role = proto.RoleWorker
		}
		members[id] = m
	}
	m := members[user(local)]
	m.Role = proto.RoleCoordinator
	members[user(local)] = m
	r.Members = members
	r.Failover = proto.Failover{Primary: user(coord), Standbys: []string{user(local)}}
	w.writeRoster(r)
}

// pendingIDs are the ids of the items the member's store holds.
func (w *world) pendingIDs() []string {
	w.t.Helper()
	var ids []string
	for _, p := range w.storeNow().Pending {
		ids = append(ids, p.ID)
	}
	return ids
}

// Plan 00002 Task 1.7: a human post made while no coordinator held the room is in the room and
// its index and delivered to nobody. A seat promoted on a team that declares a standby is given
// each such post when its index is built, however old.
func TestAPromotedStandbyIsGivenTheHumanPostsNoCoordinatorAnswered(t *testing.T) {
	w := newWorld(t)
	w.inQuestions(alice, false)
	posts := w.seed(w.qroom(), 3)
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
	for _, id := range posts {
		if !slices.Contains(got, id) {
			t.Errorf("the post %s made before the promotion is not an item; items %v", id, got)
		}
	}
}

// A team that declares no standby keeps the rule of QS5: a coordinator joining a room is given the
// posts made after its join and not those before it.
func TestAPromotedMemberOfATeamWithNoStandbyIsNotGivenEarlierPosts(t *testing.T) {
	w := newWorld(t)
	w.inQuestions(alice, false)
	posts := w.seed(w.qroom(), 3)
	w.clk.StepWall(1000)
	tm := w.newTeam(withIndexBuilder())
	b := watchBuilds(tm)
	r := w.startTeam(tm)
	w.batch()
	r.poll(t)
	w.invited(me)
	w.promote(me)
	r.poll(t)
	b.ended(t)
	for _, id := range w.pendingIDs() {
		if slices.Contains(posts, id) {
			t.Errorf("the post %s made before the join is an item on a team with no standby", id)
		}
	}
}
