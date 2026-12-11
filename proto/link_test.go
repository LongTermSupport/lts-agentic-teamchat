package proto

import (
	"strings"
	"testing"
)

func TestHumanFallbackIsKeptApartFromTheReply(t *testing.T) {
	h := mustHuman(t, `{"msgtype":"m.text","body":"in thread","m.relates_to":{"rel_type":"m.thread","event_id":"`+pingEvent+`",
"is_falling_back":true,"m.in_reply_to":{"event_id":"`+replyEvent+`"}}}`)
	if h.ReplyTo != "" || h.FallbackTo != replyEvent || h.ThreadRoot != pingEvent {
		t.Fatalf("thread fallback = %+v", h)
	}
	h = mustHuman(t, `{"msgtype":"m.text","body":"in thread","m.relates_to":{"rel_type":"m.thread","event_id":"`+pingEvent+`",
"is_falling_back":false,"m.in_reply_to":{"event_id":"`+replyEvent+`"}}}`)
	if h.FallbackTo != "" {
		t.Fatalf("a chosen reply is no fallback: %+v", h)
	}
}

func TestLinkOfAHuman(t *testing.T) {
	cases := map[string]struct {
		h    Human
		want Link
		text string
	}{
		"top-level":     {Human{}, Link{}, "top-level, no reply link"},
		"room reply":    {Human{ReplyTo: replyEvent}, Link{Re: replyEvent}, "a room-level reply"},
		"thread reply":  {Human{ThreadRoot: pingEvent, ReplyTo: replyEvent}, Link{Root: pingEvent, Re: replyEvent}, "an in-thread reply"},
		"thread bare":   {Human{ThreadRoot: pingEvent}, Link{Root: pingEvent}, "an in-thread reply, no message named"},
		"thread fall":   {Human{ThreadRoot: pingEvent, FallbackTo: replyEvent}, Link{Root: pingEvent, Re: replyEvent, Fallback: true}, "an in-thread reply, fallback: the client named no message"},
		"unknown fall":  {Human{FallbackTo: replyEvent}, Link{Re: replyEvent}, "a room-level reply"},
		"no root reply": {Human{ReplyTo: replyEvent, ThreadRoot: ""}, Link{Re: replyEvent}, "a room-level reply"},
	}
	for name, tc := range cases {
		got := HumanLink(tc.h)
		if got != tc.want || got.Sentence() != tc.text {
			t.Errorf("%s: link = %+v %q, want %+v %q", name, got, got.Sentence(), tc.want, tc.text)
		}
	}
}

func TestQuoteIsTheFirstLineCappedToAHeadline(t *testing.T) {
	cases := map[string]struct{ in, want string }{
		"empty":      {"", ""},
		"blank":      {" \n \t\n", ""},
		"one line":   {"Which licence?", "Which licence?"},
		"first line": {"\n  Which licence?  \nand the rest", "Which licence?"},
		"long":       {strings.Repeat("é", MaxHeadline+5), strings.Repeat("é", MaxHeadline)},
	}
	for name, tc := range cases {
		if got := Quote(tc.in); got != tc.want {
			t.Errorf("%s: Quote = %q, want %q", name, got, tc.want)
		}
	}
}

func TestRootHeadlineIsOnlyAQuestionRoots(t *testing.T) {
	r := newQuestionRoom(t, 0)
	r.post(qid('a'), coordID, 9000, questionPost(1, goodQuestion, ""))
	if got := r.index.RootHeadline(qid('a')); got != "Which licence for the docs site?" {
		t.Errorf("RootHeadline of a root = %q", got)
	}
	for name, id := range map[string]string{"unknown": qid('z'), "empty": ""} {
		if got := r.index.RootHeadline(id); got != "" {
			t.Errorf("RootHeadline of %s = %q", name, got)
		}
	}
	if got := (*QuestionIndex)(nil).RootHeadline(qid('a')); got != "" {
		t.Errorf("RootHeadline of no index = %q", got)
	}
}

func TestLinkOfARelation(t *testing.T) {
	cases := map[string]struct {
		r    Relation
		want Link
	}{
		"none":     {Relation{}, Link{}},
		"reply":    {ReplyTo(replyEvent), Link{Re: replyEvent}},
		"thread":   {InThread(pingEvent, replyEvent, false), Link{Root: pingEvent, Re: replyEvent}},
		"fallback": {InThread(pingEvent, replyEvent, true), Link{Root: pingEvent, Re: replyEvent, Fallback: true}},
	}
	for name, tc := range cases {
		if got := tc.r.Link(); got != tc.want {
			t.Errorf("%s: link = %+v, want %+v", name, got, tc.want)
		}
	}
}
