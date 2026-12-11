package engine

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/team"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/wire"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// A held's content, and the quotes kept with it, change only through the methods named here: a
// writer that fills or empties h.content on its own leaves the quote cache behind it (issue 129).
var contentWriters = map[string]bool{"remember": true, "rememberAll": true, "dropContent": true, "forgetItem": true}

func TestNoCodeWritesHeldContentButTheQuoteMethods(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	sites := 0
	for _, e := range entries {
		name := e.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, perr := parser.ParseFile(fset, name, nil, 0)
		if perr != nil {
			t.Fatal(perr)
		}
		sites += checkContentWrites(t, fset, file)
	}
	if sites == 0 {
		t.Fatal("the guard found no write of held.content at all: it looks at nothing")
	}
}

// checkContentWrites reports each write of a .content map in file made outside the quote methods,
// and returns how many writes it saw in all.
func checkContentWrites(t *testing.T, fset *token.FileSet, file *ast.File) int {
	t.Helper()
	sites := 0
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			if !isContentWrite(n) {
				return true
			}
			sites++
			if !contentWriters[fn.Name.Name] {
				t.Errorf("%s: %s writes held.content itself; use remember, rememberAll, dropContent or forgetItem",
					fset.Position(n.Pos()), fn.Name.Name)
			}
			return true
		})
	}
	return sites
}

func isContentSel(e ast.Expr) bool {
	sel, ok := e.(*ast.SelectorExpr)
	return ok && sel.Sel.Name == "content"
}

// isContentWrite is whether n assigns into, deletes from, copies into or clears a .content map.
func isContentWrite(n ast.Node) bool {
	switch x := n.(type) {
	case *ast.AssignStmt:
		for _, l := range x.Lhs {
			if ix, ok := l.(*ast.IndexExpr); ok && isContentSel(ix.X) {
				return true
			}
		}
	case *ast.CallExpr:
		return isContentCall(x)
	}
	return false
}

func isContentCall(x *ast.CallExpr) bool {
	if len(x.Args) == 0 || !isContentSel(x.Args[0]) {
		return false
	}
	switch f := x.Fun.(type) {
	case *ast.Ident:
		return f.Name == "delete" || f.Name == "clear"
	case *ast.SelectorExpr:
		return f.Sel.Name == "Copy"
	}
	return false
}

func TestAPersistedBatchIsQuotableAfterItIsDelivered(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	w.held(ops)
	w.persist(ops, humanItem(ops, 1, 1, "\n  First line  \nsecond"))
	d := w.done(wire.OpRecv, wire.TeamsArgs{})
	check(t, w.e.Ack(t.Context(), d.Ack))
	var got string
	var held bool
	w.local(func() {
		h := w.e.teams[ops]
		_, held = h.content[evID(1)]
		got = quoterOf(h)(evID(1))
	})
	if held {
		t.Fatal("the delivered item's content is still in memory")
	}
	if got != "First line" {
		t.Fatalf("the quote of a delivered item = %q, want its first line", got)
	}
}

// A target held with no first line (a blank body) has nothing to quote: the entry tells it
// `(not known)`, as proto/envelope.go documents, and no empty quote is cached.
func TestABlankBodyHasNoQuote(t *testing.T) {
	h := &held{content: map[string]proto.Verdict{}}
	h.remember("b", proto.Verdict{Human: proto.Human{Body: " \n "}})
	if got := proto.Quote(quoterOf(h)("b")); got != "" {
		t.Errorf("a blank body quoted %q", got)
	}
	if len(h.quotes.text) != 0 || len(h.quotes.order) != 0 {
		t.Errorf("a blank body was cached: %v", h.quotes.text)
	}
}

func TestRememberAllQuotesEachItem(t *testing.T) {
	h := &held{content: map[string]proto.Verdict{}}
	h.rememberAll(map[string]proto.Verdict{"a": {Human: proto.Human{Body: "alpha\nmore"}}})
	h.dropContent("a")
	if got := quoterOf(h)("a"); got != "alpha" {
		t.Fatalf("rememberAll quoted %q", got)
	}
}

func TestARedactedUnseenItemIsNotQuotable(t *testing.T) {
	h := &held{content: map[string]proto.Verdict{}}
	h.remember("x", proto.Verdict{Human: proto.Human{Body: "secret"}})
	h.remember("y", proto.Verdict{Human: proto.Human{Body: "kept"}})
	h.dropRedacted(team.Batch{Redacts: []string{"x"}})
	if got := quoterOf(h)("x"); got != "" {
		t.Errorf("a redacted item quoted %q", got)
	}
	if len(h.quotes.order) != 1 || h.quotes.order[0] != "y" {
		t.Errorf("the eviction order = %v, want only y", h.quotes.order)
	}
	h.forgetItem("y")
	if got := quoterOf(h)("y"); got != "" {
		t.Errorf("a forgotten item quoted %q", got)
	}
}

func TestARedactionThroughPersistForgetsTheQuote(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	w.held(ops)
	w.persist(ops, humanItem(ops, 1, 1, "private"))
	w.persistBatch(team.Batch{Team: ops, NextBatch: "s2", Redacts: []string{evID(1)}})
	var got string
	w.local(func() { got = quoterOf(w.e.teams[ops])(evID(1)) })
	if got != "" {
		t.Fatalf("a redacted pending item quoted %q", got)
	}
}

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

// A helds
