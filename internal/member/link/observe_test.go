package link

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/exits"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/wire"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
)

// fakeObserver keeps what a link reports of its hooks.
type fakeObserver struct {
	mu       sync.Mutex
	accepted int
	tools    int
	refused  []string
}

func (o *fakeObserver) ToolHook() {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.tools++
}

func (o *fakeObserver) toolHooks() int {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.tools
}

func (o *fakeObserver) HookAccepted() {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.accepted++
}

func (o *fakeObserver) HookRefused(kind string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.refused = append(o.refused, kind)
}

func (o *fakeObserver) seen() (int, []string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.accepted, append([]string(nil), o.refused...)
}

// newObservedHookWorld is newHookWorld with obs told of every hook.
func newObservedHookWorld(t *testing.T, obs HookObserver) *linkWorld {
	t.Helper()
	w := newLinkWorld(t)
	w.cfg.Hooks = obs
	w.proc.add(os.Getpid(), pidClaude, 2000)
	w.proc.add(pidClaude, pidSession, 1001)
	w.proc.add(pidSession, 50, 1000)
	w.ready()
	w.send(wire.Msg{Kind: wire.KindPID, PID: &state.Process{PID: pidSession, StartTicks: 1000}}, nil)
	w.sync(1)
	return w
}

func TestEveryHookIsCountedByKind(t *testing.T) {
	obs := &fakeObserver{}
	w := newObservedHookWorld(t, obs)
	w.hook(wire.OpHookSessionStart)
	if acc, ref := obs.seen(); acc != 1 || len(ref) != 0 {
		t.Fatalf("one accepted hook: accepted %d, refused %v", acc, ref)
	}
	reason, n := wire.UnusableJSON, int64(3)
	w.hookWith(wire.OpHookPrompt, wire.HookArgs{Payload: wire.PayloadUnusable, Unusable: &reason, UnusableBytes: &n})
	if acc, ref := obs.seen(); acc != 1 || !reflect.DeepEqual(ref, []string{KindUnusable}) {
		t.Fatalf("an unusable payload: accepted %d, refused %v", acc, ref)
	}
	// The hook's process now descends from nothing the link knows.
	w.proc.add(os.Getpid(), 9999, 2000)
	w.hook(wire.OpHookPrompt)
	end := w.args(wire.OpHookSessionEnd)
	logout := "logout"
	end.Reason = &logout
	w.hookWith(wire.OpHookSessionEnd, end)
	acc, ref := obs.seen()
	if acc != 1 || !reflect.DeepEqual(ref, []string{KindUnusable, KindChain, KindChain}) {
		t.Fatalf("a refused prompt and a refused session end: accepted %d, refused %v", acc, ref)
	}
}

// A session end of reason clear or resume judges no facts, so it is no sign of life: it is told as
// a hook that was neither accepted nor refused, as a pre-tool-use hook is.
func TestClearEndIsNoSign(t *testing.T) {
	for _, reason := range []string{state.SourceClear, state.SourceResume} {
		t.Run(reason, func(t *testing.T) {
			obs := &fakeObserver{}
			w := newObservedHookWorld(t, obs)
			end := w.args(wire.OpHookSessionEnd)
			end.Reason = &reason
			w.hookWith(wire.OpHookSessionEnd, end)
			acc, ref := obs.seen()
			if acc != 0 || len(ref) != 0 || obs.toolHooks() != 1 {
				t.Errorf("session end %q: accepted %d, refused %v, unjudged %d; want 0, none, 1", reason, acc, ref, obs.toolHooks())
			}
		})
	}
}

// A refused session end answers Claude Code {} and exit 0, as it always did, and the refusal is
// logged by the server under the hook's op with the refusal's own text.
func TestRefusedEndLogged(t *testing.T) {
	w := newObservedHookWorld(t, &fakeObserver{})
	w.proc.add(os.Getpid(), 9999, 2000)
	end := w.args(wire.OpHookSessionEnd)
	logout := "logout"
	end.Reason = &logout
	if answer := w.hookWith(wire.OpHookSessionEnd, end); answer != "{}" {
		t.Fatalf("a refused session end answered %q, want {}", answer)
	}
	if got := w.log.String(); !strings.Contains(got, "link: "+wire.OpHookSessionEnd+": ") {
		t.Fatalf("link.log lacks the refusal of the session end: %q", got)
	}
}

func TestANilObserverIsANoOp(t *testing.T) {
	w := newHookWorld(t)
	w.hook(wire.OpHookSessionStart)
	w.proc.add(os.Getpid(), 9999, 2000)
	w.hook(wire.OpHookPrompt)
}

func TestKindOfNamesEachRefusal(t *testing.T) {
	notStarted := newFactsWorld(t)
	chain := newFactsWorld(t)
	chain.s.SetSessionPID(state.Process{PID: pidSession, StartTicks: 999})
	socket := newFactsWorld(t)
	socket.s.SetSessionPID(state.Process{PID: pidSession, StartTicks: 1000})
	socketFacts := socket.facts(wire.OpHookSessionStart, sessA, state.SourceStartup)
	socketFacts.Socket = socket.runtime + "/cc-socks/999.sock"
	second := newFactsWorld(t)
	second.s.SetSessionPID(state.Process{PID: pidSession, StartTicks: 1000})
	second.s.SetClaude(state.Process{PID: pidHook, StartTicks: 1002})
	transcript := newFactsWorld(t)
	transcript.s.SetSessionPID(state.Process{PID: pidSession, StartTicks: 1000})
	transcriptFacts := transcript.facts(wire.OpHookSessionStart, sessA, state.SourceStartup)
	transcriptFacts.Transcript = "/elsewhere.jsonl"
	source := newFactsWorld(t)
	source.s.SetSessionPID(state.Process{PID: pidSession, StartTicks: 1000})
	id := newFactsWorld(t)
	id.s.SetSessionPID(state.Process{PID: pidSession, StartTicks: 1000})
	check(t, id.s.AcceptFacts(id.facts(wire.OpHookSessionStart, sessA, state.SourceStartup)))
	for _, c := range []struct {
		name string
		err  error
		want string
	}{
		{"not started", notStarted.s.AcceptFacts(notStarted.facts(wire.OpHookPrompt, sessA, "")), KindNotStarted},
		{"chain", chain.s.AcceptFacts(chain.facts(wire.OpHookPrompt, sessA, "")), KindChain},
		{"socket", socket.s.AcceptFacts(socketFacts), KindSocket},
		{"second claude", second.s.AcceptFacts(second.facts(wire.OpHookPrompt, sessA, "")), KindSecondClaude},
		{"transcript", transcript.s.AcceptFacts(transcriptFacts), KindTranscript},
		{"source", source.s.AcceptFacts(source.facts(wire.OpHookSessionStart, sessA, "bogus")), KindSource},
		{"session id", id.s.AcceptFacts(id.facts(wire.OpHookPrompt, sessB, "")), KindSessionID},
		// Built, not driven: this pins kindOf's mapping of the facts-write refusal, not that the
		// write path produces it.
		{"facts write", errors.Join(refuseFacts(exits.CodeInternal, msgFacts), os.ErrClosed), KindFacts},
		{"anything else", os.ErrClosed, KindOther},
	} {
		if c.err == nil {
			t.Fatalf("%s: not refused", c.name)
		}
		if got := kindOf(c.err); got != c.want {
			t.Errorf("%s: kind %q, want %q: %v", c.name, got, c.want, c.err)
		}
	}
}

// The log line for a chain refusal names the peer and every pid the walk took, to where it ended.
func TestAChainRefusalLogsThePeerAndItsAncestors(t *testing.T) {
	w := newFactsWorld(t)
	w.s.SetSessionPID(state.Process{PID: pidSession, StartTicks: 999})
	if err := w.s.AcceptFacts(w.facts(wire.OpHookPrompt, sessA, "")); err == nil {
		t.Fatal("the chain was accepted")
	}
	log := w.log.String()
	for _, want := range []string{"does not descend", "peer 103", "[103 102 101 100]", "ended at 100"} {
		if !strings.Contains(log, want) {
			t.Errorf("link.log does not say %q: %q", want, log)
		}
	}
	gone := newFactsWorld(t)
	gone.s.SetSessionPID(state.Process{PID: pidSession, StartTicks: 1000})
	f := gone.facts(wire.OpHookPrompt, sessA, "")
	f.Peer = 7777
	if err := gone.s.AcceptFacts(f); err == nil {
		t.Fatal("a pid that is gone was accepted")
	}
	if log := gone.log.String(); !strings.Contains(log, "peer 7777") || !strings.Contains(log, "[7777]") || !strings.Contains(log, "ended at 7777") {
		t.Errorf("link.log for a peer that is gone: %q", log)
	}
}

// Every way answerHook returns settles the hook through l.settle, which counts a refusal, so a
// refusal added later cannot answer {} and record nothing.
func TestEveryReturnOfAnswerHookIsSettled(t *testing.T) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "hooks.go", nil, 0)
	check(t, err)
	var fn *ast.FuncDecl
	for _, d := range file.Decls {
		if f, ok := d.(*ast.FuncDecl); ok && f.Name.Name == "answerHook" {
			fn = f
		}
	}
	if fn == nil {
		t.Fatal("hooks.go has no answerHook: the guard looks at nothing")
	}
	returns := 0
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		if _, lit := n.(*ast.FuncLit); lit {
			return false
		}
		ret, ok := n.(*ast.ReturnStmt)
		if !ok {
			return true
		}
		returns++
		if len(ret.Results) != 2 || !isSettleCall(ret.Results[1]) {
			t.Errorf("%s: this return of answerHook does not end in l.settle(...)", fset.Position(ret.Pos()))
		}
		return true
	})
	if returns < 4 {
		t.Fatalf("answerHook has %d returns: the guard looks at nothing", returns)
	}
}

func isSettleCall(e ast.Expr) bool {
	call, ok := e.(*ast.CallExpr)
	if !ok {
		return false
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "settle" {
		return false
	}
	recv, ok := sel.X.(*ast.Ident)
	return ok && recv.Name == "l"
}

// The engine's liveness alarm is told every hook beside the config's observer.
func TestEngineHearsHooks(t *testing.T) {
	obs := &fakeObserver{}
	w := newObservedHookWorld(t, obs)
	if got := len(w.ln.observers()); got != 2 {
		t.Fatalf("%d observers with a config observer and an engine, want 2", got)
	}
}

// A hook whose facts were accepted is a sign of life even when the answer after them fails: the
// engine's view being down, or a line that could not be recorded, is not a refusal of the hook.
func TestAnswerErrAfterFactsCounts(t *testing.T) {
	obs := &fakeObserver{}
	w := newObservedHookWorld(t, obs)
	answerErr := errors.New("the engine's view: down")
	if got := w.ln.settle(true, true, answerErr); !errors.Is(got, answerErr) {
		t.Fatalf("settle returned %v, want the error given", got)
	}
	if acc, ref := obs.seen(); acc != 1 || len(ref) != 0 {
		t.Fatalf("an answer error after accepted facts: accepted %d, refused %v", acc, ref)
	}
	if got := w.ln.settle(true, false, answerErr); !errors.Is(got, answerErr) {
		t.Fatalf("settle returned %v", got)
	}
	if acc, ref := obs.seen(); acc != 1 || !reflect.DeepEqual(ref, []string{KindOther}) {
		t.Fatalf("an error with the facts refused: accepted %d, refused %v", acc, ref)
	}
}

// A pre-tool-use hook is told to the observers as a tool hook: neither accepted nor refused.
func TestPreToolUseIsAToolHook(t *testing.T) {
	obs := &fakeObserver{}
	w := newObservedHookWorld(t, obs)
	w.hook(wire.OpHookSessionStart)
	w.preToolUse("Bash", "ls")
	acc, ref := obs.seen()
	if acc != 1 || len(ref) != 0 || obs.toolHooks() != 1 {
		t.Fatalf("accepted %d, refused %v, tool hooks %d: want 1, none, 1", acc, ref, obs.toolHooks())
	}
}
