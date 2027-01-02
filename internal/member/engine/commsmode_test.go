package engine

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/exits"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/team"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/wire"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/testwait"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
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

// A mail account's engine holds that one team only (Plan 00024 Task 1.12, the coordinator's ruling):
// the account lives in a process of its own, and ordinary seats are left as they are. An add that
// would put a mail team beside any other team, or any other team beside a mail team, is refused at
// the add with a named reason, and what is already held is untouched.
func TestAMailTeamIsNotAddedBesideAnotherTeam(t *testing.T) {
	for _, mailFirst := range []bool{false, true} {
		name := "a mail team added to an engine holding an ordinary team"
		if mailFirst {
			name = "an ordinary team added to an engine holding a mail team"
		}
		t.Run(name, func(t *testing.T) {
			w := newWorld(t, state.DeliverySocket)
			held, added := tid(t, "ops"), tid(t, "alpha")
			if mailFirst {
				held, added = added, held
				w.mailSeat(held, proto.PurposeMailOut)
			} else {
				w.mailSeat(added, proto.PurposeMailIn)
			}
			f := w.held(held)
			err := w.e.Add(t.Context(), added, w.seat(added, false, encodeStore(t, w.newStore(added))), nil, "")
			if !errors.Is(err, ErrMailAccountAlone) {
				t.Fatalf("add beside a different kind of team: %v, want ErrMailAccountAlone", err)
			}
			if !strings.Contains(err.Error(), added.String()) {
				t.Errorf("the refusal does not name the team it refused: %v", err)
			}
			var got []paths.TeamID
			w.local(func() { got = w.e.order() })
			if !slices.Equal(got, []paths.TeamID{held}) {
				t.Errorf("held after the refused add: %v, want only %s", got, held)
			}
			select {
			case <-f.running:
			default:
				t.Errorf("the team already held is not running after the refused add")
			}
		})
	}
}

// Two mail accounts are two accounts: the second is refused as well, whatever its kind.
func TestASecondMailTeamIsRefused(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	first, second := tid(t, "alpha"), tid(t, "beta")
	w.mailSeat(first, proto.PurposeMailIn)
	w.mailSeat(second, proto.PurposeMailOut)
	w.held(first)
	err := w.e.Add(t.Context(), second, w.seat(second, false, encodeStore(t, w.newStore(second))), nil, "")
	if !errors.Is(err, ErrMailAccountAlone) {
		t.Fatalf("a second mail team: %v, want ErrMailAccountAlone", err)
	}
}

// The rule is judged again when a team learns its kind: a seat whose bundle was torn at the add looks
// ordinary then, so it is added beside an ordinary team, and reads as a mail account later. The one
// taken down is the learner, with the reason named; the ordinary team keeps serving every op, and is
// not refused by a neighbour's file.
func TestATeamThatLearnsItIsAMailAccountBesideAnotherIsTakenDownAlone(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	w.held(tid(t, "ops"))
	torn := tid(t, "alpha")
	f := w.fake(torn)
	check(t, w.e.Add(t.Context(), torn, w.seat(torn, true, encodeStore(t, w.newStore(torn))), nil, ""))
	<-f.running
	f.mu.Lock()
	f.commsKind = proto.PurposeMailIn
	f.mu.Unlock()

	d := w.e.Serve(t.Context(), wire.Request{Op: wire.OpSay, Args: []byte(`{}`)}, &recorder{})
	if d.Error != nil && strings.Contains(d.Error.Message, "mail account") {
		t.Fatalf("an ordinary team's say was refused for a neighbour's kind: %+v", d)
	}
	var hl team.Health
	var stopped <-chan struct{}
	w.local(func() { hl, stopped = w.e.teams[torn].shown(), w.e.teams[torn].stopped })
	if !hl.Down || !strings.Contains(hl.DownCause, "holds that one team only") {
		t.Errorf("the learner's health is %+v, want down with the one-team reason", hl)
	}
	select {
	case <-stopped:
	case <-time.After(testwait.Budget):
		t.Fatal("the learner's team goroutine was not stopped")
	}
	// A request that names the taken-down learner is refused with the one-team reason, as a mail
	// account's, not judged as an ordinary seat's: the team stays a mail account for its life, so no
	// ordinary op reaches a handler with its credentials.
	for _, op := range []string{"hello", "again"} {
		a := w.say(&torn, op, "someone")
		if a.d.Error == nil || !strings.Contains(a.d.Error.Message, "one team only") {
			t.Errorf("a say naming the taken-down learner: %+v, want a refusal naming the one-team rule", a.d)
		}
	}
	w.local(func() {
		if o := w.e.teams[tid(t, "ops")].shown(); o.Down || o.Stopped != "" {
			t.Errorf("the ordinary team was shown %+v by a neighbour's file", o)
		}
	})
}

// A mail team alone is held, and ordinary teams together are held as before.
func TestAMailTeamAloneAndOrdinaryTeamsTogetherAreHeld(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	w.mailSeat(tid(t, "alpha"), proto.PurposeMailOut)
	w.held(tid(t, "alpha"))
	w2 := buildWorld(t, state.DeliverySocket, func(*Config) {}, func(*Engine) {})
	w2.held(tid(t, "ops"))
	w2.held(tid(t, "beta"))
}

// The room seat is no mail account: it is in main and meta as well, so its bundle's room-seat kind
// does not put its team in mail mode (it syncs and runs a session as an ordinary seat does). What it
// may do is the room seat's own allow-list (roomseat_test.go), which gates the engine, so it too is
// held alone.
func TestARoomSeatAloneIsHeldAndIsNotInMailMode(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	w.mailSeat(tid(t, "alpha"), proto.KindRoomSeat)
	w.held(tid(t, "alpha"))
	d := w.e.Serve(t.Context(), wire.Request{Op: wire.OpRecv, Args: []byte(`{"team":null}`)}, &recorder{})
	if d.Error != nil && (strings.Contains(d.Error.Message, "mail account") || strings.Contains(d.Error.Message, "comms room seat")) {
		t.Fatalf("a room seat's recv was refused as a mail account's or the seat's own: %+v", d)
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

// How a request that names a taken-down mail team is answered, per op: refused with the one-team
// reason, served (status alone: it shows the team down), or an op that names no team at all. An op
// the table does not classify fails the walk, so a new op is red until someone says which it is.
const (
	namedRefused = "refused"
	namedServed  = "served"
	namesNoTeam  = "names no team"
)

// takenDownTable is each op's class and the args that name the team and are otherwise valid for the
// op, so the refusal is the rule's and not an argument error ahead of it. "ID" stands for any well
// formed event id.
var takenDownTable = map[string]struct{ class, args string }{
	wire.OpRecv:             {namedRefused, `{"team":"alpha"}`},
	wire.OpInbox:            {namedRefused, `{"team":"alpha"}`},
	wire.OpStatus:           {namedServed, `{"team":"alpha"}`},
	wire.OpWait:             {namedRefused, `{"team":"alpha","timeout_s":1}`},
	wire.OpVerify:           {namedRefused, `{"team":"alpha","id":"$e","room":null}`},
	wire.OpHistory:          {namedRefused, `{"team":"alpha","room":"main","limit":1}`},
	wire.OpMedia:            {namedRefused, `{"team":"alpha","id":"$e","room":null,"out":null}`},
	wire.OpPermalink:        {namedRefused, `{"team":"alpha","id":"$e"}`},
	wire.OpReply:            {namedRefused, `{"team":"alpha","id":"$e","verb":null,"ref":null,"to_coordinator":false,"quiet":false}`},
	wire.OpSay:              {namedRefused, `{"team":"alpha","to":["x"],"to_coordinator":false,"wait_contact":false,"quiet":false}`},
	wire.OpPing:             {namedRefused, `{"team":"alpha","verb":"ping","ref":null,"to":["x"],"to_coordinator":false,"branch":null}`},
	wire.OpRestart:          {namedRefused, `{"team":"alpha","seat":"x"}`},
	wire.OpReport:           {namedRefused, `{"team":"alpha"}`},
	wire.OpAskHuman:         {namedRefused, `{"team":"alpha","for":[],"re":[],"remind_after_s":null,"check":false,"handoff":false,"direct":false}`},
	wire.OpThread:           {namedRefused, `{"team":"alpha","q":"q","note":false,"notify":false,"quiet":false}`},
	wire.OpClose:            {namedRefused, `{"team":"alpha","qs":["q"]}`},
	wire.OpReopen:           {namedRefused, `{"team":"alpha","q":"q"}`},
	wire.OpRetitle:          {namedRefused, `{"team":"alpha","q":"q"}`},
	wire.OpBump:             {namedRefused, `{"team":"alpha","qs":["q"],"waiting":false,"note":null,"min_age_s":0}`},
	wire.OpQuestions:        {namedRefused, `{"team":"alpha","all":false,"waiting":false,"for":null,"digest":false}`},
	wire.OpSentStatus:       {namedRefused, `{"team":"alpha","id":null,"all_open":true}`},
	wire.OpDropped:          {namedRefused, `{"team":"alpha"}`},
	wire.OpMailNotice:       {namedRefused, `{"team":"alpha","event":"$e","kind":"new"}`},
	wire.OpBatch:            {namedRefused, `{"actions":[{"line":1,"op":"say","args":{"team":"alpha","to":["x"],"to_coordinator":false,"wait_contact":false,"quiet":false},"stdin":"x","stdin_bytes":0}]}`},
	wire.OpHookSessionStart: {namesNoTeam, `{}`},
	wire.OpHookPrompt:       {namesNoTeam, `{}`},
	wire.OpHookStop:         {namesNoTeam, `{}`},
	wire.OpHookSessionEnd:   {namesNoTeam, `{}`},
	wire.OpHookPreToolUse:   {namesNoTeam, `{}`},
}

// Plan 00024 Task 1.12, go-qa-ci's table: a taken-down mail team is down for every op that names it.
// Only status answers (it shows the team down); every other op that names a team is refused with the
// one-team reason, verify included, so a team that counts for nothing is never read with the mail
// account's credentials. The walk is over the wire package's own table of ops.
func TestARequestNamingATakenDownMailTeamIsRefusedForEveryOpButStatus(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	w.held(tid(t, "ops"))
	torn := tid(t, "alpha")
	f := w.fake(torn)
	check(t, w.e.Add(t.Context(), torn, w.seat(torn, true, encodeStore(t, w.newStore(torn))), nil, ""))
	<-f.running
	f.mu.Lock()
	f.commsKind = proto.PurposeMailIn
	f.mu.Unlock()
	// The first Serve judges the rule and takes the learner down; status is served for it.
	if d := w.e.Serve(t.Context(), wire.Request{V: 1, Op: wire.OpStatus, Args: []byte(`{"team":null}`)}, &recorder{}); d.Error != nil {
		t.Fatalf("status taking the learner down: %+v", d)
	}
	for _, op := range wire.Ops() {
		row, ok := takenDownTable[op]
		if !ok {
			t.Errorf("op %q is not classified in takenDownTable: say whether a request naming a taken-down mail team is refused, served or names no team", op)
			continue
		}
		if row.class == namesNoTeam {
			continue
		}
		stdin := "x"
		d := w.e.Serve(t.Context(), wire.Request{V: 1, Op: op, Args: []byte(row.args), Stdin: &stdin}, &recorder{})
		switch row.class {
		case namedServed:
			if d.Error != nil && strings.Contains(d.Error.Message, "one team only") {
				t.Errorf("op %s naming the taken-down team was refused: %+v", op, d)
			}
		case namedRefused:
			if d.Error == nil || !strings.Contains(d.Error.Message, "one team only") {
				t.Errorf("op %s naming the taken-down team: %+v, want a refusal naming the one-team rule", op, d)
			}
		}
	}
	for op := range takenDownTable {
		if !slices.Contains(wire.Ops(), op) {
			t.Errorf("takenDownTable classifies %q, which is not an op", op)
		}
	}
}
