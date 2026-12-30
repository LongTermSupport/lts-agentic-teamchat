package engine

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/wire"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// What the room seat's engine does with each op (Plan 00024 Task 1.6). The seat reads text an
// outsider steers, so it posts nothing that carries words of its own: it has no say, no direct
// message to another seat, no report and no question verb. An allow-list, so an op added to the link
// later is refused for the seat until someone allows it on purpose. The receipt it posts in meta is
// the engine's own, not an op.
const (
	seatRefused = "refused"
	seatAllowed = "allowed"
)

// roomSeatTable is every op's class, with args that are valid for it, so the refusal is the rule's
// and not an argument error ahead of it.
var roomSeatTable = map[string]struct{ class, args string }{
	wire.OpRecv:       {seatAllowed, `{"team":null}`},
	wire.OpInbox:      {seatAllowed, `{"team":null}`},
	wire.OpStatus:     {seatAllowed, `{"team":null}`},
	wire.OpWait:       {seatAllowed, `{"team":null,"timeout_s":1}`},
	wire.OpVerify:     {seatAllowed, `{"team":null,"id":"$e","room":null}`},
	wire.OpHistory:    {seatRefused, `{"team":null,"room":"main","limit":1}`},
	wire.OpMedia:      {seatRefused, `{"team":null,"id":"$e","room":null,"out":null}`},
	wire.OpPermalink:  {seatRefused, `{"team":null,"id":"$e"}`},
	wire.OpReply:      {seatRefused, `{"team":null,"id":"$e","verb":null,"ref":null,"to_coordinator":false,"quiet":false}`},
	wire.OpSay:        {seatRefused, `{"team":null,"to":["x"],"to_coordinator":false,"wait_contact":false,"quiet":false}`},
	wire.OpPing:       {seatRefused, `{"team":null,"verb":"ping","ref":null,"to":["x"],"to_coordinator":false,"branch":null}`},
	wire.OpRestart:    {seatRefused, `{"team":null,"seat":"x"}`},
	wire.OpReport:     {seatRefused, `{"team":null}`},
	wire.OpAskHuman:   {seatRefused, `{"team":null,"for":[],"re":[],"remind_after_s":null,"check":false,"handoff":false,"direct":false}`},
	wire.OpThread:     {seatRefused, `{"team":null,"q":"q","note":false,"notify":false,"quiet":false}`},
	wire.OpClose:      {seatRefused, `{"team":null,"qs":["q"]}`},
	wire.OpReopen:     {seatRefused, `{"team":null,"q":"q"}`},
	wire.OpRetitle:    {seatRefused, `{"team":null,"q":"q"}`},
	wire.OpBump:       {seatRefused, `{"team":null,"qs":["q"],"waiting":false,"note":null,"min_age_s":0}`},
	wire.OpQuestions:  {seatRefused, `{"team":null,"all":false,"waiting":false,"for":null,"digest":false}`},
	wire.OpSentStatus: {seatRefused, `{"team":null,"id":null,"all_open":true}`},
	wire.OpDropped:    {seatRefused, `{"team":null}`},
	// The one thing the seat posts: the notice that mail waits, closed in form.
	wire.OpMailNotice: {seatAllowed, `{"team":null,"event":"$e","kind":"new"}`},
	wire.OpBatch:      {seatRefused, `{"actions":[{"line":1,"op":"say","args":{"team":null,"to":["x"],"to_coordinator":false,"wait_contact":false,"quiet":false},"stdin":"x"}]}`},
	// The hooks are the harness's own, and they carry no text of the seat's.
	wire.OpHookSessionStart: {seatAllowed, `{}`},
	wire.OpHookPrompt:       {seatAllowed, `{}`},
	wire.OpHookStop:         {seatAllowed, `{}`},
	wire.OpHookSessionEnd:   {seatAllowed, `{}`},
	wire.OpHookPreToolUse:   {seatAllowed, `{}`},
}

// TestTheRoomSeatPostsOnlyClosedFormAndSaysToNoSeat is H2's test: a free-text post, a say and a
// direct message by the room seat are each refused by the kit, and so is every other op that is not
// allowed on purpose. The gate is asked directly (the allowed ops would run their handlers), and
// every op the wire package has must be classified.
func TestTheRoomSeatPostsOnlyClosedFormAndSaysToNoSeat(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	seat := tid(t, "alpha")
	w.mailSeat(seat, proto.KindRoomSeat)
	w.held(seat)
	for _, op := range wire.Ops() {
		row, ok := roomSeatTable[op]
		if !ok {
			t.Errorf("op %q is not classified in roomSeatTable: say whether the room seat may use it", op)
			continue
		}
		stdin := "x"
		done, refused := w.e.mailRefusal(t.Context(), wire.Request{V: 1, Op: op, Args: []byte(row.args), Stdin: &stdin})
		switch row.class {
		case seatAllowed:
			if refused {
				t.Errorf("op %s was refused for the room seat: %+v", op, done)
			}
		case seatRefused:
			if !refused || done.Error == nil || !strings.Contains(done.Error.Message, "comms room seat") {
				t.Errorf("op %s: refused %v, %+v, want a refusal that names the comms room seat", op, refused, done)
			}
		}
	}
	for op := range roomSeatTable {
		if !slices.Contains(wire.Ops(), op) {
			t.Errorf("roomSeatTable classifies %q, which is not an op", op)
		}
	}
}

// The room seat is held alone, as a mail account is: the allow-list gates the engine, so a team
// beside the seat would have its own verbs refused for the seat's sake.
func TestARoomSeatIsNotAddedBesideAnotherTeam(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	w.held(tid(t, "ops"))
	added := tid(t, "alpha")
	w.mailSeat(added, proto.KindRoomSeat)
	err := w.e.Add(t.Context(), added, w.seat(added, false, encodeStore(t, w.newStore(added))), nil, "")
	if !errors.Is(err, ErrMailAccountAlone) {
		t.Fatalf("add of a room seat beside another team: %v, want ErrMailAccountAlone", err)
	}
}
