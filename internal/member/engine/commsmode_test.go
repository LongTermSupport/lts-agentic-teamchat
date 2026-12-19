package engine

import (
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/exits"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/wire"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// Plan 00024 Task 1.12: a mail account's engine is an allow-list and not a switch that turns main
// off. It serves verify and status and refuses every other op by name, whatever the op's args, so
// an op added later is refused until someone allows it on purpose. The walk below is over the wire
// package's own table of ops.
func TestAMailAccountsEngineServesOnlyVerifyAndStatus(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	f := w.held(tid(t, "alpha"))
	f.mu.Lock()
	f.commsKind = proto.PurposeMailOut
	f.mu.Unlock()
	allowed := []string{wire.OpVerify, wire.OpStatus}
	for _, op := range wire.Ops() {
		if slices.Contains(allowed, op) {
			continue
		}
		for name, args := range map[string]string{"empty args": `{}`, "no args": ``, "junk args": `not json`} {
			d := w.e.Serve(t.Context(), wire.Request{Op: op, Args: []byte(args)}, &recorder{})
			if d.Error == nil || d.Error.Code != exits.CodeUsage || !strings.Contains(d.Error.Message, "mail account") {
				t.Errorf("op %s with %s from a mail account: %+v, want a usage refusal naming the mail account", op, name, d)
			}
		}
	}
	// Status is served, and verify reaches the team.
	if d, out := w.serve(t.Context(), wire.OpStatus, wire.TeamsArgs{}); d.Error != nil && strings.Contains(d.Error.Message, "mail account") {
		t.Errorf("status was refused as a mail account's: %+v %s", d, out.kinds())
	}
	f.mu.Lock()
	f.verified.ID = evID(5)
	f.mu.Unlock()
	if d := w.done(wire.OpVerify, wire.VerifyArgs{ID: evID(5)}); d.Error != nil {
		t.Errorf("verify from a mail account: %+v", d)
	}
}

// An engine that holds a mail account's team among others serves only the allow-list for all of
// them: it cannot tell which team a request is for before it resolves it, and it is not told to
// guess. A mail account's seat holds its one team; this keeps a mistaken second team from opening a
// door.
func TestAnEngineHoldingAMailTeamAmongOthersServesOnlyTheAllowList(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	w.held(tid(t, "ops"))
	f := w.held(tid(t, "alpha"))
	f.mu.Lock()
	f.commsKind = proto.PurposeMailIn
	f.mu.Unlock()
	if d := w.e.Serve(t.Context(), wire.Request{Op: wire.OpSay, Args: []byte(`{}`)}, &recorder{}); d.Error == nil || d.Error.Code != exits.CodeUsage {
		t.Fatalf("say with a mail team held: %+v, want a usage refusal", d)
	}
}

// With no mail team held, nothing is refused by the gate: every op reaches its own handler as before.
func TestAnEngineWithNoMailTeamIsNotGated(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	w.held(tid(t, "alpha"))
	d := w.e.Serve(t.Context(), wire.Request{Op: wire.OpSay, Args: []byte(`{}`)}, &recorder{})
	if d.Error != nil && strings.Contains(d.Error.Message, "mail account") {
		t.Fatalf("an ordinary seat's say was refused as a mail account's: %+v", d)
	}
}
