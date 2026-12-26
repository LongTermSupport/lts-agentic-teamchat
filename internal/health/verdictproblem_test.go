package health

import (
	"slices"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// Plan 00003 Task 3.3 unit 3b: which seats the host tells the team of because their link has no
// reading of the keeper. Only a seat that holds a floor is told: a stale or unreadable word of a
// role with no floor is the link's own business, since the keeper writes no verdict for it. A word
// that says nothing of the model (ok, unverified, below), none, and a word the host does not know
// are not told of; a below is the demotion's, never this list's.
func TestSeatsWithAProblemVerdict(t *testing.T) {
	cases := []struct {
		name  string
		seats []SeatFacts
		want  []string
	}{
		{"no seats", nil, nil},
		{"a worker whose link says stale", []SeatFacts{{"w1", proto.RoleWorker, word(proto.ModelVerdictStale)}}, []string{"w1"}},
		{"a reviewer whose link says unreadable", []SeatFacts{{"r1", proto.RoleReviewer, word(proto.ModelVerdictUnreadable)}}, []string{"r1"}},
		{"both words, handles in order", []SeatFacts{
			{"w2", proto.RoleWorker, word(proto.ModelVerdictStale)},
			{"w1", proto.RoleCollaborator, word(proto.ModelVerdictUnreadable)},
		}, []string{"w1", "w2"}},
		{"a coordinator with the same word", []SeatFacts{{"c1", proto.RoleCoordinator, word(proto.ModelVerdictStale)}}, nil},
		{"a liaison with the same word", []SeatFacts{{"l1", proto.RoleLiaison, word(proto.ModelVerdictStale)}}, nil},
		{"a seat already suspended", []SeatFacts{{"w1", proto.RoleSuspended, word(proto.ModelVerdictStale)}}, nil},
		{"no verdict", []SeatFacts{{"w1", proto.RoleWorker, nil}}, nil},
		{"ok", []SeatFacts{{"w1", proto.RoleWorker, word(state.VerdictOK)}}, nil},
		{"unverified", []SeatFacts{{"w1", proto.RoleWorker, word(state.VerdictUnverified)}}, nil},
		{"below", []SeatFacts{{"w1", proto.RoleWorker, word(state.VerdictBelow)}}, nil},
		{"a word the host does not know", []SeatFacts{{"w1", proto.RoleWorker, word("SECRET")}}, nil},
		{"an empty word", []SeatFacts{{"w1", proto.RoleWorker, word("")}}, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			before := slices.Clone(c.seats)
			got := SeatsWithAProblemVerdict(c.seats)
			if !slices.Equal(got, c.want) {
				t.Fatalf("seats told of = %v, want %v", got, c.want)
			}
			if !slices.EqualFunc(before, c.seats, func(a, b SeatFacts) bool {
				return a.Handle == b.Handle && a.Role == b.Role && (a.Verdict == nil) == (b.Verdict == nil)
			}) {
				t.Fatalf("the input changed: %v, was %v", c.seats, before)
			}
		})
	}
}
