package engine

import (
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/exits"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/wire"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
)

// Plan 00015: thread --note notifies only with --notify; the post waits on no one either way.
func TestThreadNoteNotifiesOnlyByChoice(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	f := w.coordinating(ops)
	countQuestion(t, f, ops, evID(qOwnEv), agent(ops, 1), startWall)
	if a := w.q(wire.OpThread, wire.ThreadArgs{Q: "Q1", Note: true, Notify: true}, new("Needs a look.")); a.d.Error != nil {
		t.Fatalf("thread --note --notify = %v", a.d.Error)
	}
	c := sentContent(t, f, 0)
	if c.MsgType != "m.text" || c.Thread.Wait || !slices.Equal(c.mentioned(), []string{alice(ops)}) || !strings.Contains(c.Formatted, `href="https://matrix.to/#/`+alice(ops)+`"`) {
		t.Errorf("a notifying note = %v", c)
	}
}

// A reply that answers a human posts without the mention under --quiet, and still goes in the
// thread, with its link-back, which is quiet too.
func TestReplyQuietPostsNoMention(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	f := w.coordinating(ops, qHumanTopEv)
	countQuestion(t, f, ops, evID(qOwnEv), agent(ops, 1), startWall)
	humanPost(t, f, ops, evID(qHumanTopEv), "Q1: MIT", "", startWall+1)
	a := w.reply(wire.ReplyArgs{ID: evID(qHumanTopEv), Quiet: true}, new("MIT it is."))
	if a.d.Error != nil || a.out.kinds() != "sent,sent" {
		t.Fatalf("reply --quiet = %v, records %s", a.d.Error, a.out.kinds())
	}
	for i := range 2 {
		c := sentContent(t, f, i)
		if len(c.mentioned()) != 0 || strings.Contains(c.Formatted, `href="https://matrix.to/#/`+alice(ops)) {
			t.Errorf("send %d notifies: %v", i, c)
		}
	}
	if c := sentContent(t, f, 0); c.Rel.EventID != evID(qOwnEv) {
		t.Errorf("a quiet answer leaves the thread: %v", c)
	}
}

// The refusals name the contradiction, before anything is sent.
func TestQuietRefusalsNameTheContradiction(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	f := w.coordinating(ops)
	countQuestion(t, f, ops, evID(qOwnEv), agent(ops, 1), startWall)
	for name, tc := range map[string]struct {
		args wire.ThreadArgs
		want string
	}{
		"quiet on a waiting post": {wire.ThreadArgs{Q: "Q1", Quiet: true}, "--quiet"},
		"both":                    {wire.ThreadArgs{Q: "Q1", Note: true, Quiet: true, Notify: true}, "--quiet"},
		"notify without note":     {wire.ThreadArgs{Q: "Q1", Notify: true}, "--notify"},
	} {
		d := firstOf(w.q(wire.OpThread, tc.args, new("x")))
		refusedCode(t, name, d, exits.CodeUsage)
		if !strings.Contains(d.Error.Message, tc.want) {
			t.Errorf("%s: %q does not name %s", name, d.Error.Message, tc.want)
		}
	}
	d := firstOf(w.reply(wire.ReplyArgs{ID: evID(qOwnEv), Verb: new("ack"), Quiet: true}, nil))
	refusedCode(t, "reply --verb --quiet", d, exits.CodeUsage)
	if !strings.Contains(d.Error.Message, "--quiet") {
		t.Errorf("reply --verb --quiet: %q", d.Error.Message)
	}
}
