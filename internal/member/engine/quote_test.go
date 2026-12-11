package engine

import (
	"strconv"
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

func TestQuoteOutlivesDeliveredContent(t *testing.T) {
	h := &held{content: map[string]proto.Verdict{}}
	post := proto.Verdict{Human: proto.Human{Body: "\n  Ship it today  \nsecond line"}}
	h.remember("p", post)
	delete(h.content, "p")
	if got := quoterOf(h)("p"); got != "Ship it today" {
		t.Errorf("a delivered post's quote = %q, want its first line only", got)
	}
	if got := quoterOf(h)("other"); got != "" {
		t.Errorf("an unseen event quoted %q", got)
	}
}

func TestQuoteCacheIsBounded(t *testing.T) {
	h := &held{content: map[string]proto.Verdict{}}
	for i := range maxQuotes + 10 {
		id := "e" + strconv.Itoa(i)
		h.remember(id, proto.Verdict{Human: proto.Human{Body: "line " + id}})
		delete(h.content, id)
	}
	if len(h.quotes.text) != maxQuotes || len(h.quotes.order) != maxQuotes {
		t.Fatalf("cache holds %d/%d, want %d", len(h.quotes.text), len(h.quotes.order), maxQuotes)
	}
	if got := quoterOf(h)("e0"); got != "" {
		t.Errorf("the oldest quote survived: %q", got)
	}
	if got := quoterOf(h)("e" + strconv.Itoa(maxQuotes+9)); got == "" {
		t.Error("the newest quote was lost")
	}
}
