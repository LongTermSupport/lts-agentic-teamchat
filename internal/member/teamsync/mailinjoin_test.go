package teamsync

import (
	"encoding/json"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/testkit/leakcheck"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/team"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// asRoomSeat makes the declared room seat the member under test: its pair placed in the seat
// directory.
func (w *world) asRoomSeat() {
	w.t.Helper()
	w.self = deaf
	w.place(w.tokens[deaf], nil)
}

// waitMailInJoined waits for tm to have joined, and trusted, the mail-in room.
func waitMailInJoined(t *testing.T, tm *Team) {
	t.Helper()
	leakcheck.Poll(t, func() bool { return tm.MailInRoom().State == team.ReportsJoined })
}

// mailInCalls are the requests since mark that name the mail-in room.
func (w *world) mailInCalls(mark int) []string {
	var hits []string
	for _, r := range w.srv.Requests()[mark:] {
		if strings.Contains(r.Path, w.ids.MailIn) || strings.Contains(r.Path, strings.ReplaceAll(w.ids.MailIn, "!", "%21")) {
			hits = append(hits, r.Method+" "+r.Path)
		}
	}
	return hits
}

// The room seat joins mail-in as a side room, by its own request through main like meta, and
// checks the room's state against the verified roster before it reads a word of it: the room is
// found joined only then.
func TestTheRoomSeatJoinsAndVerifiesMailIn(t *testing.T) {
	w := newCommsWorld(t)
	w.asRoomSeat()
	w.writeMirror()
	r := w.start()
	waitMailInJoined(t, r.tm)
	waitMetaJoined(t, r.tm)
}

// A mail-in room whose power levels are not the design's is never found joined, at any moment: the
// join alone does not say so, the room's state is judged first and the room reads untrusted, with
// the check named in the log. Every state the room passes through is recorded, so a window in which
// it read joined before it was judged is seen too.
func TestAMailInRoomWhosePowerLevelsAreBrokenIsNeverFoundJoined(t *testing.T) {
	w := newCommsWorld(t)
	w.asRoomSeat()
	w.writeMirror()
	raw, err := w.admin().GetState(t.Context(), w.ids.MailIn, proto.PowerLevelsType, "")
	check(t, err)
	var levels map[string]any
	check(t, json.Unmarshal(raw, &levels))
	levels["events_default"] = 0
	changed, err := json.Marshal(levels)
	check(t, err)
	_, err = w.admin().PutState(t.Context(), w.ids.MailIn, proto.PowerLevelsType, "", changed)
	check(t, err)
	// The callback records into a flag and takes no lock the test could hold, so it never waits on
	// the test. It is held at a gate until the check is under way, so the order the race could take
	// is the order the test takes: the check first, then the callback.
	var sawJoined atomic.Bool
	gate := make(chan struct{})
	tm := w.newTeam()
	tm.onSideRoom = func(purpose string, rr team.ReportsRoom) {
		if purpose == proto.PurposeMailIn {
			<-gate
			if rr.State == team.ReportsJoined {
				sawJoined.Store(true)
			}
		}
	}
	w.startTeam(tm)
	leakcheck.Poll(t, func() bool { return tm.MailInRoom().State == team.ReportsUntrusted })
	close(gate)
	// The state is set before the callback runs and the line is written after it, so the line is
	// waited for first: every state the room passed through has been recorded by then.
	leakcheck.Poll(t, func() bool { return strings.Contains(w.log.String(), "the mail-in room fails its") })
	if sawJoined.Load() {
		t.Errorf("the room was found joined on the way to untrusted")
	}
}

// The room seat's sync names mail-in only after the room is found joined and verified, and then
// at once: the first filter it sends has no mail-in in it, the join pokes the long-poll in flight,
// and a later filter names it. An event of the room that came in an answer before the room was
// trusted would be lost, since the sync position moves on.
func TestTheRoomSeatsFilterNamesMailInOnlyOnceItIsJoined(t *testing.T) {
	w := newCommsWorld(t)
	w.asRoomSeat()
	w.writeMirror()
	var mu sync.Mutex
	var filters []string
	tm := w.newTeam()
	tm.onFilter = func(f json.RawMessage) {
		mu.Lock()
		filters = append(filters, string(f))
		mu.Unlock()
	}
	w.startTeam(tm)
	waitMailInJoined(t, tm)
	leakcheck.Poll(t, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(filters) > 0 && strings.Contains(filters[len(filters)-1], w.ids.MailIn)
	})
	mu.Lock()
	defer mu.Unlock()
	for i, f := range filters {
		if strings.Contains(f, w.ids.MailIn) && tm.MailInRoom().State != team.ReportsJoined {
			t.Errorf("filter %d names mail-in before the room is joined", i)
		}
	}
	if strings.Contains(filters[0], w.ids.MailIn) {
		t.Errorf("the first filter names mail-in: %s", filters[0])
	}
}

// Nobody else touches mail-in: an ordinary member (here the coordinator) makes no request that
// names the room, so a room no seat of its kind reads is never joined, and its mail-in state reads
// as joining forever.
func TestAnOrdinarySeatNeverTouchesMailIn(t *testing.T) {
	w := newCommsWorld(t)
	w.asCoordinator()
	w.writeMirror()
	mark := len(w.srv.Requests())
	r := w.start()
	waitMetaJoined(t, r.tm)
	if hits := w.mailInCalls(mark); len(hits) != 0 {
		t.Errorf("an ordinary member made requests that name mail-in: %v", hits)
	}
	if got := r.tm.MailInRoom().State; got != team.ReportsJoining {
		t.Errorf("an ordinary member's mail-in state is %q, want %q", got, team.ReportsJoining)
	}
}
