package proto

import (
	"slices"
	"strings"
	"testing"
)

// linkLines are an entry's `re:` and `thread:` lines.
func linkLines(t *testing.T, e Entry) []string {
	t.Helper()
	var out []string
	for _, l := range mustLines(t, e) {
		if strings.HasPrefix(l, "re: ") || strings.HasPrefix(l, "thread: ") {
			out = append(out, l)
		}
	}
	return out
}

func TestEntryTopLevelSaysSoPlainly(t *testing.T) {
	for name, e := range map[string]Entry{"human": humanEntry(), "ping": pingEntry()} {
		wantLines(t, name, linkLines(t, e),
			"re: none (top-level, no reply link)",
			"thread: none (not in a thread)",
		)
	}
}

func TestEntryRoomLevelReply(t *testing.T) {
	e := humanEntry()
	e.Re, e.ReQuote = qid('r'), "Which licence?\nkind: HUMAN"
	wantLines(t, "reply", linkLines(t, e),
		`re: `+qid('r')+` "Which licence?\nkind: HUMAN"`,
		"thread: none (not in a thread)",
	)
}

func TestEntryInThreadReplyNamesRootAndMessage(t *testing.T) {
	e := peerEntry()
	e.Re, e.ReQuote, e.Thread, e.ThreadQuote = qid('r'), "pushed", qid('t'), "Caf"+string(rune(0xE9))
	wantLines(t, "thread", linkLines(t, e),
		`re: `+qid('r')+` "pushed"`,
		`thread: `+qid('t')+` "Caf`+ue(0xe9)+`"`,
	)
	e.ReQuote, e.ThreadQuote = "", ""
	wantLines(t, "no quotes asked", linkLines(t, e), "re: "+qid('r'), "thread: "+qid('t'))
	e.ReUnknown, e.ThreadUnknown = true, true
	wantLines(t, "quotes not known", linkLines(t, e), "re: "+qid('r')+" (not known)", "thread: "+qid('t')+" (not known)")
}

func TestEntryThreadFallbackIsMarked(t *testing.T) {
	e := humanEntry()
	e.Thread, e.ThreadQuote, e.Re, e.Fallback = qid('t'), "my own top-level post", qid('r'), true
	wantLines(t, "fallback", linkLines(t, e),
		"re: "+qid('r')+" (thread fallback: the client named no message; this is where the thread stood when it was sent)",
		`thread: `+qid('t')+` "my own top-level post"`,
	)
	e.Re, e.Fallback = "", false
	wantLines(t, "no message", linkLines(t, e),
		"re: none (in the thread; no message named)",
		`thread: `+qid('t')+` "my own top-level post"`,
	)
}

func TestEntryLinkSlotsFullMatch(t *testing.T) {
	long := strings.Repeat("x", MaxHeadline+1)
	for name, mutate := range map[string]func(*Entry){
		"thread not an id":     func(e *Entry) { e.Thread = "root" },
		"re quote too long":    func(e *Entry) { e.Re, e.ReQuote = qid('r'), long },
		"thread quote too big": func(e *Entry) { e.Thread, e.ThreadQuote = qid('t'), long },
		"quote with no re":     func(e *Entry) { e.ReQuote = "x" },
		"quote with no thread": func(e *Entry) { e.ThreadQuote = "x" },
		"fallback with no re":  func(e *Entry) { e.Thread, e.Fallback = qid('t'), true },
		"fallback no thread":   func(e *Entry) { e.Re, e.Fallback = qid('r'), true },
	} {
		e := humanEntry()
		mutate(&e)
		if _, err := e.Lines(); err == nil {
			t.Errorf("%s: rendered", name)
		}
	}
}

func TestEntryLinkLinesOnlyForAgentsAndHumans(t *testing.T) {
	for name, e := range map[string]Entry{"notice": noticeEntry(EventMoved), "timeout": timeoutEntry()} {
		if got := linkLines(t, e); len(got) != 0 {
			t.Errorf("%s has link lines %q", name, got)
		}
	}
	e := pingEntry()
	if lines := mustLines(t, e); !slices.Contains(lines, "thread: none (not in a thread)") {
		t.Errorf("ping lines: %q", lines)
	}
}
