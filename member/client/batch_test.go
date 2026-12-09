package client

import (
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-go-kit/term"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/wire"
)

// Plan 00008 D4: `batch` is one request, one op, whose actions the link checks whole before it
// sends the first.

func TestABatchIsOneRequestOfItsActions(t *testing.T) {
	w := newWorld(t)
	w.stdin = strings.NewReader(
		`{"args":["say","--to","bob"],"body":"hello"}` + "\n" +
			`{"args":["ping","review","docs/a.md","--to","bob"]}` + "\n" +
			`{"args":["close","Q4"]}` + "\n")
	l := w.listen(doneOK)
	if code := w.do("batch", "--team", "alpha"); code != term.ExitOK {
		t.Fatalf("exit %d %q", code, w.stderr.String())
	}
	req := l.request(t)
	if req.Op != wire.OpBatch || req.Stdin != nil || req.DeadlineMS != (boot0+time.Minute).Milliseconds() {
		t.Fatalf("request %+v", req)
	}
	var a wire.BatchArgs
	if err := wire.DecodeArgs(req.Args, &a); err != nil {
		t.Fatal(err)
	}
	ops := []string{wire.OpSay, wire.OpPing, wire.OpClose}
	if len(a.Actions) != len(ops) {
		t.Fatalf("%d actions", len(a.Actions))
	}
	for i, act := range a.Actions {
		if act.Op != ops[i] || act.Line != i+1 || !strings.Contains(string(act.Args), `"alpha"`) {
			t.Errorf("action %d = %+v", i, act)
		}
	}
	if a.Actions[0].Stdin == nil || *a.Actions[0].Stdin != "hello" || a.Actions[1].Stdin != nil {
		t.Errorf("stdin of say %v, of ping %v", a.Actions[0].Stdin, a.Actions[1].Stdin)
	}
}

// An action the verb itself refuses before any request, as an empty text, refuses the batch whole
// and connects to no link.
func TestABatchWithARefusableActionConnectsToNoLink(t *testing.T) {
	for name, in := range map[string]string{
		"an empty say":    `{"args":["say","--to","bob"],"body":"ok"}` + "\n" + `{"args":["say","--to","bob"],"body":""}` + "\n",
		"a line no parse": `{"args":["say","--to","bob"],"body":"ok"}` + "\n" + "nonsense\n",
	} {
		w := newWorld(t)
		w.stdin = strings.NewReader(in)
		if code := w.do("batch"); code == term.ExitOK || !strings.Contains(w.stderr.String(), "line 2") ||
			!strings.Contains(w.stderr.String(), "nothing was sent") {
			t.Errorf("%s: exit %d, stderr %q", name, code, w.stderr.String())
		}
	}
}
