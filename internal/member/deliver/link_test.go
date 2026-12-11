package deliver_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/deliver"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// linkOf is the `re:` and `thread:` lines of the one entry built from item.
func linkOf(t *testing.T, item deliver.Item) []string {
	t.Helper()
	var out []string
	for _, l := range strings.Split(build(t, []deliver.Item{item}, deliver.Facts{}).Text, "\n") {
		if strings.HasPrefix(l, "re: ") || strings.HasPrefix(l, "thread: ") {
			out = append(out, l)
		}
	}
	return out
}

func quoter(event string) string {
	return map[string]string{
		id('t'): "\n  Which licence?  \nand more",
		id('r'): "Apache or MIT",
	}[event]
}

func TestEntryLinkByWhatStartedTheThread(t *testing.T) {
	humanInThread := func(h proto.Human) deliver.Item {
		it := human('h', sentMS, "in thread")
		it.Verdict.Human = h
		it.Quote = quoter
		return it
	}
	peerWith := func(r proto.Relation) deliver.Item {
		it := peer('e', sentMS, "reply")
		it.Verdict.Content.Relation = r
		it.Quote = quoter
		return it
	}
	fallbackNote := " (thread fallback: the client named no message; this is where the thread stood when it was sent)"
	cases := map[string]struct {
		item deliver.Item
		want []string
	}{
		"human top-level": {human('h', sentMS, "hi"), []string{"re: none (top-level, no reply link)", "thread: none (not in a thread)"}},
		"human room reply": {
			humanInThread(proto.Human{Body: "x", ReplyTo: id('r')}),
			[]string{`re: ` + id('r') + ` "Apache or MIT"`, "thread: none (not in a thread)"},
		},
		"human thread on its own post, fallback": {
			humanInThread(proto.Human{Body: "x", ThreadRoot: id('t'), FallbackTo: id('t')}),
			[]string{`re: ` + id('t') + ` "Which licence?"` + fallbackNote, `thread: ` + id('t') + ` "Which licence?"`},
		},
		"human thread chosen reply": {
			humanInThread(proto.Human{Body: "x", ThreadRoot: id('t'), ReplyTo: id('r')}),
			[]string{`re: ` + id('r') + ` "Apache or MIT"`, `thread: ` + id('t') + ` "Which licence?"`},
		},
		"peer rich reply": {
			peerWith(proto.ReplyTo(id('r'))),
			[]string{`re: ` + id('r') + ` "Apache or MIT"`, "thread: none (not in a thread)"},
		},
		"peer thread reply": {
			peerWith(proto.InThread(id('t'), id('r'), false)),
			[]string{`re: ` + id('r') + ` "Apache or MIT"`, `thread: ` + id('t') + ` "Which licence?"`},
		},
		"peer fallback": {
			peerWith(proto.InThread(id('t'), id('t'), true)),
			[]string{`re: ` + id('t') + ` "Which licence?"` + fallbackNote, `thread: ` + id('t') + ` "Which licence?"`},
		},
		"peer top-level": {peerWith(proto.Relation{}), []string{"re: none (top-level, no reply link)", "thread: none (not in a thread)"}},
		"unknown quotes": {func() deliver.Item {
			it := peerWith(proto.InThread(id('x'), id('y'), false))
			return it
		}(), []string{"re: " + id('y') + " (not known)", "thread: " + id('x') + " (not known)"}},
	}
	for name, tc := range cases {
		if got := linkOf(t, tc.item); !slices.Equal(got, tc.want) {
			t.Errorf("%s:\n got %q\nwant %q", name, got, tc.want)
		}
	}
}

// A human's own top-level post and a reply in its thread: the delivery names the thread root
// and, as a fallback, the message the client chose.
func TestThreadGoldens(t *testing.T) {
	inThread := human('h', sentMS, "yes, Apache")
	inThread.Verdict.Human = proto.Human{Body: "yes, Apache", ThreadRoot: id('t'), FallbackTo: id('t')}
	inThread.Quote = quoter
	chosen := peer('e', sentMS, "pushed")
	chosen.Verdict.Content.Relation = proto.InThread(id('t'), id('r'), false)
	chosen.Quote = quoter
	for name, item := range map[string]deliver.Item{"human-thread-fallback": inThread, "peer-thread": chosen} {
		pin(t, name, build(t, []deliver.Item{item}, deliver.Facts{}).Text)
	}
}

func TestEntryLinkOfAPingAnswerIsItsPing(t *testing.T) {
	answer := ping('a', sentMS)
	answer.Verdict.Content.Ping = proto.Ping{Verb: proto.VerbDone, To: []string{worker}}
	answer.Verdict.Content.Relation = proto.AnswerTo(id('q'))
	answer.Verdict.Answer = &proto.Answer{Ping: id('q'), Verb: proto.VerbDone}
	want := []string{"re: " + id('q'), "thread: " + id('q')}
	if got := linkOf(t, answer); !slices.Equal(got, want) {
		t.Errorf("answer link = %q, want %q", got, want)
	}
}

func TestEntryLinkWithNoQuoter(t *testing.T) {
	it := peer('e', sentMS, "reply")
	it.Verdict.Content.Relation = proto.InThread(id('t'), id('r'), false)
	want := []string{"re: " + id('r'), "thread: " + id('t')}
	if got := linkOf(t, it); !slices.Equal(got, want) {
		t.Errorf("link = %q, want %q", got, want)
	}
}
