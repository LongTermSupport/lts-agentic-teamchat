package engine

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/exits"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/wire"
	"github.com/LongTermSupport/lts-agentic-teamchat/matrix"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
)

// Plan 00008 D4, Task 3.2: one op checks every action of a batch with its composer before the
// first is sent, so a composer's refusal refuses the batch whole; then the actions are sent in
// order.

// batchAct is one action of a batch request: its line, op, args and stdin.
func batchAct(t *testing.T, line int, op string, args any, stdin *string) wire.BatchAction {
	t.Helper()
	raw, err := json.Marshal(args)
	check(t, err)
	return wire.BatchAction{Line: line, Op: op, Args: raw, Stdin: stdin}
}

func (w *world) batch(acts ...wire.BatchAction) answer {
	w.t.Helper()
	return w.request(w.t.Context(), wire.OpBatch, wire.BatchArgs{Actions: acts}, nil)
}

func sayAct(t *testing.T, line int, team *paths.TeamID, text string, to ...string) wire.BatchAction {
	t.Helper()
	return batchAct(t, line, wire.OpSay, wire.SayArgs{Team: team, To: to}, &text)
}

func TestABatchSendsItsActionsInOrder(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	f := w.sending(ops)
	a := w.batch(sayAct(t, 1, &ops, "first", "repo.2"), sayAct(t, 2, &ops, "second", "alice"),
		batchAct(t, 3, wire.OpPing, wire.PingArgs{Team: &ops, Verb: "review", Ref: new(reviewRef), To: []string{"repo.3"}}, nil))
	if a.d.Error != nil || len(a.out.recs) != 3 {
		t.Fatalf("the batch = %+v %v, records %s", a.d, a.d.Error, a.out.kinds())
	}
	if got := f.notices.sent(); len(got) != 3 {
		t.Fatalf("sent %v, want three", got)
	}
	if c := contentOf(t, lastContent(t, f)); c.Ping.Verb != "review" {
		t.Errorf("the last send is %+v, want the ping", c)
	}
}

// A refusal of the second action's composer, of any kind, sends nothing: not the first action
// either.
func TestABatchIsRefusedWholeForAComposersRefusal(t *testing.T) {
	cases := map[string]struct {
		second wire.BatchAction
		code   string
	}{
		"an addressee that is no member": {sayAct(t, 2, nil, "x", "nobody"), exits.CodeUnknownMember},
		"a body the composer refuses":    {sayAct(t, 2, nil, "my token "+memberAccess, "repo.2"), exits.CodeSecret},
		"a duplicate of the first":       {sayAct(t, 2, nil, "first", "repo.2"), exits.CodeDuplicate},
		"a reply to an id that is no item": {
			batchAct(t, 2, wire.OpReply, wire.ReplyArgs{ID: "$" + strings.Repeat("z", 43)}, new("x")), exits.CodeNotFound,
		},
		"an empty text": {sayAct(t, 2, nil, "", "repo.2"), exits.CodeEmpty},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t, state.DeliverySocket)
			ops := tid(t, "ops")
			f := w.sending(ops)
			a := w.batch(sayAct(t, 1, &ops, "first", "repo.2"), c.second)
			refusedCode(t, name, a.d, c.code)
			if !strings.Contains(a.d.Error.Message, "line 2") || !strings.Contains(a.d.Error.Message, "nothing was sent") {
				t.Errorf("the refusal does not name line 2 and that nothing was sent: %q", a.d.Error.Message)
			}
			if got := f.notices.sent(); len(got) != 0 || len(a.out.recs) != 0 {
				t.Errorf("sent %v, records %s, before the batch was refused", got, a.out.kinds())
			}
		})
	}
}

// A failure that happens only at send time stops the batch there, names the line and the
// actions already sent.
func TestABatchStopsAtASendTimeFailureAndNamesIt(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	f := w.sending(ops)
	f.notices.setSendErr(matrix.StatusError("PUT", "/send", 400, "M_BAD_JSON"))
	a := w.batch(sayAct(t, 4, &ops, "first", "repo.2"), sayAct(t, 5, &ops, "second", "repo.2"))
	refusedCode(t, "a refused PUT", a.d, exits.CodeInternal)
	msg := a.d.Error.Message
	if !strings.Contains(msg, "stopped at line 4") || !strings.Contains(msg, "sent before it: 0") || !strings.Contains(msg, "M_BAD_JSON") {
		t.Errorf("the failure says %q", msg)
	}
}

func TestABatchOfNoActionIsRefused(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	w.sending(ops)
	refusedCode(t, "no action", w.batch().d, exits.CodeUsage)
	refusedCode(t, "an op that is no send", w.batch(batchAct(t, 1, wire.OpRecv, wire.TeamsArgs{}, nil)).d, exits.CodeUsage)
}

// A report is checked with the rest, and a thread or a close, which cannot be composed ahead,
// runs at its turn after the sends before it: its failure names its line and what was sent.
func TestABatchRunsWhatCannotBeComposedAheadAtItsTurn(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	w.sending(ops)
	a := w.batch(
		batchAct(t, 1, wire.OpReport, wire.ReportArgs{Team: &ops}, new("Headline\nbody")),
		sayAct(t, 2, &ops, "second", "repo.2"),
		batchAct(t, 3, wire.OpClose, wire.CloseArgs{Team: &ops, Qs: []string{"Q99"}}, nil),
		sayAct(t, 4, &ops, "never", "repo.2"))
	if a.d.Error == nil {
		t.Fatalf("closing a question that is none was answered %+v", a.d)
	}
	if msg := a.d.Error.Message; !strings.Contains(msg, "stopped at line 3") || !strings.Contains(msg, "sent before it: 2") {
		t.Errorf("the failure says %q", msg)
	}
	if len(a.out.recs) != 2 {
		t.Errorf("records %s, want the two sends before the close", a.out.kinds())
	}
	bad := w.batch(batchAct(t, 1, wire.OpThread, map[string]any{"nope": 1}, nil))
	refusedCode(t, "a thread with args it does not have", bad.d, exits.CodeSchema)
}

// An action's own args that are not its op's refuse the batch whole, as does an op that is no send.
func TestABatchRefusesArgsThatAreNotTheirOps(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	f := w.sending(ops)
	for _, op := range []string{wire.OpSay, wire.OpPing, wire.OpReply, wire.OpReport, wire.OpClose} {
		d := w.batch(sayAct(t, 1, &ops, "first", "repo.2"), batchAct(t, 2, op, map[string]any{"nope": 1}, nil)).d
		refusedCode(t, op, d, exits.CodeSchema)
	}
	if got := f.notices.sent(); len(got) != 0 {
		t.Errorf("sent %v", got)
	}
}
