package engine

import (
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/team"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// rootTeam answers only the question roots; any other team method is a nil call.
type rootTeam struct {
	team.Team
	roots map[string]string
}

func (r rootTeam) QuestionRoot(id string) string { return r.roots[id] }

func TestQuoterReadsHeldContentThenQuestionRoots(t *testing.T) {
	human, peer, note := "h", "p", "n"
	h := &held{
		content: map[string]proto.Verdict{
			human: {Human: proto.Human{Body: "\nMy own post\nmore"}},
			peer:  {Content: proto.Content{Text: proto.Text{Text: "pushed it"}}},
			note:  {Content: proto.Content{Body: "body only"}},
		},
		team: rootTeam{roots: map[string]string{"q": "Which licence?"}},
	}
	for id, want := range map[string]string{human: "\nMy own post\nmore", peer: "pushed it", note: "body only", "q": "Which licence?", "unknown": ""} {
		if got := quoterOf(h)(id); got != want {
			t.Errorf("quote of %q = %q, want %q", id, got, want)
		}
	}
	if got := quoterOf(&held{})("q"); got != "" {
		t.Errorf("a team-less held quoted %q", got)
	}
}
