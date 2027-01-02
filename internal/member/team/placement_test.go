package team

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// A part-written refusal says how many items and drops were written, and is the refusal it wraps.
func TestPartWrittenNamesHowMuchWasWrittenAndWrapsTheRefusal(t *testing.T) {
	refusal := errors.New("the server refused")
	p := &PartWritten{IDs: []string{"a", "b"}, Err: refusal}
	if got := p.Error(); !strings.Contains(got, "the server refused") || !strings.Contains(got, "2 of the batch's items and drops written") {
		t.Errorf("got %q", got)
	}
	if !errors.Is(p, refusal) {
		t.Error("a part-written refusal is not the refusal it wraps")
	}
}

// Own questions content places a question with its body, a thread post with its form and a
// top-level link as a reply, and nothing for a link in a thread, content that does not decode, or
// content that is not a questions post.
func TestPlacementOfPlacesAQuestionAndAThreadPostAndNothingElse(t *testing.T) {
	ev := "$" + strings.Repeat("p", 43)
	thread := func(inner string) string {
		return `{"body":"ok","m.relates_to":{"rel_type":"m.thread","event_id":"` + ev + `","is_falling_back":true,"m.in_reply_to":{"event_id":"` + ev + `"}},"teamchat.thread":` + inner + `}`
	}
	q, ok := PlacementOf("t1", json.RawMessage(`{"body":"Q3 Which?","teamchat.question":{"v":1,"n":3}}`))
	if !ok || q.Txn != "t1" || q.Question == nil || q.Question.N != 3 || q.Body != "Q3 Which?" || q.Thread != nil {
		t.Errorf("a question: got %+v, %v", q, ok)
	}
	th, ok := PlacementOf("t2", json.RawMessage(thread(`{"v":1,"n":3,"close":true}`)))
	if !ok || th.Txn != "t2" || th.Thread == nil || th.Thread.N != 3 || !th.Thread.Close || th.Question != nil {
		t.Errorf("a thread post: got %+v, %v", th, ok)
	}
	// A link-back is a top-level reply (no thread relation) whose thread object names the answer
	// it links to: it decodes, so only the placement refuses it.
	linkBack := `{"body":"ok","m.relates_to":{"m.in_reply_to":{"event_id":"` + ev + `"}},"teamchat.thread":{"v":1,"n":3,"link":"` + ev + `"}}`
	v, err := proto.Parse(json.RawMessage(linkBack))
	if err != nil {
		t.Fatal(err)
	}
	if dc, reason := proto.DecodeContent(v, proto.QuestionKeys); reason != "" || dc.Key != proto.KeyThread || dc.Thread.Link != ev {
		t.Fatalf("the link-back does not decode as one: %+v, reason %q", dc, reason)
	}
	// A top-level link answers the post it replies to, so it places as a plain reply to it.
	ln, ok := PlacementOf("t3", json.RawMessage(linkBack))
	if !ok || ln.Txn != "t3" || ln.Question != nil || ln.Thread == nil || *ln.Thread != (proto.PlacedThread{ReplyTo: ev}) {
		t.Errorf("a top-level link: got %+v, %v", ln, ok)
	}
	// A question whose number is not a number is refused by the decode, not by the placement.
	notNumber := `{"body":"Q3 Which?","teamchat.question":{"v":1,"n":"three"}}`
	v, err = proto.Parse(json.RawMessage(notNumber))
	if err != nil {
		t.Fatal(err)
	}
	if dc, reason := proto.DecodeContent(v, proto.QuestionKeys); reason == "" || dc.Key != "" {
		t.Fatalf("content that does not decode came back as %+v with reason %q, want a reason and empty content", dc, reason)
	}
	for name, content := range map[string]string{
		"not json":               `not json`,
		"does not decode":        notNumber,
		"a link in a thread":     thread(`{"v":1,"n":3,"link":"` + ev + `"}`),
		"not a questions post":   `{"body":"hi","teamchat.text":{"v":1}}`,
		"neither question nor t": `{"body":"hi"}`,
	} {
		if p, ok := PlacementOf("t", json.RawMessage(content)); ok {
			t.Errorf("%s: placed %+v", name, p)
		}
	}
}
