package engine

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/exits"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/wire"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
)

// ask-human refuses a question that runs a list together in one line, with and without --check,
// names the line and the layout wanted, and sends nothing; the text is never quoted.
func TestAskHumanRefusesAListInOneLine(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	f := w.coordinating(ops)
	body := askBody + "\nOptions: (a) MIT; (b) CC-BY; (c) neither"
	for _, check := range []bool{true, false} {
		d := firstOf(w.q(wire.OpAskHuman, wire.AskArgs{Check: check}, &body))
		refusedCode(t, "a list in one line", d, exits.CodeBody)
		if m := d.Error.Message; !strings.Contains(m, "line 5") || !strings.Contains(m, "one to a line") || strings.Contains(m, "MIT") {
			t.Errorf("check %v: the refusal = %q", check, m)
		}
	}
	if len(f.notices.sent()) != 0 {
		t.Errorf("a refused question was sent: %v", f.notices.sent())
	}
}

// A post for a human holds no list run together in one line (issue 198): markers that run in order
// from the first in one line (a then b, 1 then 2), or three semicolon clauses past a length, are
// refused, and the same items one per block, a table, a fenced block and a short sentence are not.
func TestAListInOneLineIsFound(t *testing.T) {
	long := "Do the first thing now; then do the second thing later; and finally do the third thing at the end of the week"
	for _, c := range []struct {
		name string
		text string
		line int
	}{
		{"lettered", "Headline\n\nOptions (a) first; (b) second; (c) third", 3},
		{"lettered alone", "(a) first (b) second", 1},
		{"numbered with a paren", "Intro\n1) first 2) second 3) third", 2},
		{"numbered with a dot", "1. first 2. second", 1},
		{"after a label", "Options: 1. keep it 2. drop it", 1},
		{"semicolons", "ok\n" + long, 2},
		{"markers in a row", "(a) (b) (c)", 1},
		{"numbers in a row", "1. 2.", 1},
		{"capitals in parentheses", "(A) keep it (B) drop it", 1},
		{"capitals with a paren", "A) first B) second", 1},
		{"no space before the marker", "Options:(a) x,(b) y", 1},
		{"a fence never closed does not hide the rest", "```\ncode\n(a) one (b) two", 3},
	} {
		if line, found := ListInOneLine(c.text); !found || line != c.line {
			t.Errorf("%s: line %d found %v, want line %d", c.name, line, found, c.line)
		}
	}
}

func TestTheSameItemsOneToABlockAreNotAListInOneLine(t *testing.T) {
	for _, c := range []struct{ name, text string }{
		{"one per line", "Options:\n(a) first\n(b) second\n(c) third"},
		{"numbered per line", "Options:\n1. first\n2. second\n3. third"},
		{"one enumerator", "Step 1. do the thing"},
		{"a table", "| 1. first | 2. second |\n|---|---|"},
		{"a fenced block", "Run:\n```\n(a) first (b) second\n1. one 2. two\n```\nthen wait"},
		{"a short sentence with a semicolon", "It failed; retry it."},
		{"three short clauses", "a; b; c"},
		{"sentences ending in numbers", "Merged kit PR 44. Next is PR 45."},
		{"numbers out of order", "It took 12. Then 3. Ports 8080,22. Done"},
		{"two abbreviations in parentheses", "Both (CI) and (PR) passed"},
		{"markers that do not start at the first", "see 3) and 4) below"},
		{"version numbers", "Versions 1.2 and 2.0 shipped on 3.5 hardware"},
		{"no list", "A plain question with no list at all."},
		{"empty", ""},
	} {
		if line, found := ListInOneLine(c.text); found {
			t.Errorf("%s: line %d refused", c.name, line)
		}
	}
}
