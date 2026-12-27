package view

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-teamchat/matrix"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// Plan 00003 Task 3.3 unit 3a: the view's model verdict of a seat is the word of the seat's newest
// `teamchat.model_verdict` event in the meta room, newest by the homeserver's own timestamp and not by
// the order the page gives it. It counts only while that event is no older than proto.ModelVerdictFresh,
// only from a seat the roster accepts as a coordinator or a worker, and a tie at the newest timestamp
// decides nothing for that seat. A verdict event of any other sender is counted, to be said as a problem.

const (
	vSeatA = "@a:host.example"
	vSeatB = "@b:host.example"
	vOther = "@z:host.example"
)

var vAccepted = map[string]string{vSeatA: "seat-a", vSeatB: "seat-b"}

// verdictEvent is one meta room event of sender at ts: a model verdict of word, or, when word is
// empty, a kit announce.
func verdictEvent(t *testing.T, n int, sender string, ts int64, word string) json.RawMessage {
	t.Helper()
	var content proto.Value
	var err error
	if word == "" {
		content, err = proto.KitAnnounceContent()
	} else {
		content, err = proto.ModelVerdictContent(word)
	}
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(map[string]any{
		"type": proto.MessageType, "event_id": fmt.Sprintf("$%043d", n), "sender": sender,
		"origin_server_ts": ts, "content": json.RawMessage(content.Compact()),
	})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestAVerdictIsTheNewestEventsWordByTheHomeserversTimestamp(t *testing.T) {
	const oldest = 1_000
	ev := func(n int, sender string, ts int64, word string) json.RawMessage {
		return verdictEvent(t, n, sender, ts, word)
	}
	other := json.RawMessage(`{"type":"m.room.message","content":{"msgtype":"m.text"}}`)
	rows := []struct {
		name   string
		events []json.RawMessage // newest first, as a page gives them
		want   map[string]string
	}{
		{"one fresh below", []json.RawMessage{ev(1, vSeatA, 2_000, "below")}, map[string]string{"seat-a": "below"}},
		{"older below then newer ok", []json.RawMessage{
			ev(2, vSeatA, 3_000, "ok"), ev(1, vSeatA, 2_000, "below"),
		}, map[string]string{"seat-a": "ok"}},
		{"older ok then newer below", []json.RawMessage{
			ev(2, vSeatA, 3_000, "below"), ev(1, vSeatA, 2_000, "ok"),
		}, map[string]string{"seat-a": "below"}},
		{"the page order is not the time order", []json.RawMessage{
			ev(1, vSeatA, 2_000, "below"), ev(2, vSeatA, 3_000, "ok"),
		}, map[string]string{"seat-a": "ok"}},
		{"equal timestamps decide nothing for that seat", []json.RawMessage{
			ev(2, vSeatA, 3_000, "ok"), ev(1, vSeatA, 3_000, "below"), ev(3, vSeatB, 2_500, "below"),
		}, map[string]string{"seat-b": "below"}},
		{"the newest event being too old decides nothing", []json.RawMessage{
			ev(1, vSeatA, oldest-1, "below"),
		}, map[string]string{}},
		{"the bound itself is fresh", []json.RawMessage{ev(1, vSeatA, oldest, "below")}, map[string]string{"seat-a": "below"}},
		{"an unknown word is carried and decides nothing here", []json.RawMessage{
			ev(1, vSeatA, 2_000, "shaky"),
		}, map[string]string{"seat-a": "shaky"}},
		{"other meta events between verdicts change no answer", []json.RawMessage{
			ev(3, vSeatA, 4_000, ""), ev(2, vSeatA, 3_000, "below"), other,
		}, map[string]string{"seat-a": "below"}},
		{"each seat has its own", []json.RawMessage{
			ev(2, vSeatB, 3_000, "ok"), ev(1, vSeatA, 2_000, "below"),
		}, map[string]string{"seat-a": "below", "seat-b": "ok"}},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			got, refused := verdictsIn(row.events, vAccepted, nil, oldest)
			if !maps.Equal(got, row.want) || refused != 0 {
				t.Fatalf("verdicts %v, refused %d, want %v, none refused", got, refused, row.want)
			}
		})
	}
}

// workerBelow has the worker post a below verdict in the meta room.
func (w *world) workerBelow(t *testing.T) {
	t.Helper()
	c := w.seat(t, worker)
	if _, err := c.Join(t.Context(), w.rooms.Meta); err != nil {
		t.Fatalf("the worker joins meta: %v", err)
	}
	content, err := proto.ModelVerdictContent("below")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Send(t.Context(), w.rooms.Meta, proto.MessageType, "", content.Compact()); err != nil {
		t.Fatalf("the worker posts a verdict: %v", err)
	}
}

func TestTheViewCarriesAFreshVerdictOfAnEnrolledSeat(t *testing.T) {
	w := newWorld(t)
	if got := w.read(t).Verdicts; len(got) != 0 {
		t.Fatalf("no verdict posted, yet %v", got)
	}
	w.workerBelow(t)
	if got := w.read(t).Verdicts; !maps.Equal(got, map[string]string{worker: "below"}) {
		t.Fatalf("verdicts = %v, want the worker's below", got)
	}
}

// busyMeta serves a meta room that only ever holds fresh events that are no verdict, but for the
// worker's one verdict on its first page: every page is full and there is always one more behind it, so
// the coordinator's verdict, which would lie further back, is never reached.
type busyMeta struct {
	Admin
	meta   string
	worker json.RawMessage
	n      int
}

func (b *busyMeta) Messages(ctx context.Context, room string, req matrix.MessagesRequest) (matrix.MessagesPage, error) {
	if room != b.meta {
		return b.Admin.Messages(ctx, room, req)
	}
	b.n++
	chunk := make([]json.RawMessage, req.Limit)
	for i := range chunk {
		chunk[i] = json.RawMessage(fmt.Sprintf(`{"type":%q,"origin_server_ts":%d,"sender":%q,"content":{"msgtype":"m.notice","body":"x"}}`,
			proto.MessageType, fixedNow().UnixMilli(), vOther))
	}
	if b.n == 1 {
		chunk[0] = b.worker
	}
	return matrix.MessagesPage{Chunk: chunk, Start: fmt.Sprintf("s%d", b.n), End: fmt.Sprintf("s%d", b.n+1)}, nil
}

// A read that stops at its bound is a read that could not reach a verdict for every seat: it says a
// problem and carries no word at all, though a seat's verdict lies in the pages it did read.
func TestAReadThatStopsAtItsBoundIsSaidAsAProblemAndCarriesNoVerdict(t *testing.T) {
	w := newWorld(t)
	in := w.input(t)
	workerID := proto.UserID(worker, in.Team.ServerName)
	r := &reader{a: &busyMeta{Admin: w.admin, meta: in.Rooms.Meta, worker: verdictEvent(t, 1, workerID, fixedNow().UnixMilli(), "below")}, in: in, server: in.Team.ServerName}
	if err := r.verdicts(t.Context()); err != nil {
		t.Fatalf("a capped read is a problem, not an error: %v", err)
	}
	if len(r.view.Verdicts) != 0 {
		t.Fatalf("verdicts of a read that stopped at its bound = %v, want none", r.view.Verdicts)
	}
	if len(r.view.Problems) != 1 || !strings.Contains(r.view.Problems[0].What, "may not be read") {
		t.Fatalf("problems = %+v, want the one that says the verdicts may not be read", r.view.Problems)
	}
}

func TestAVerdictPastTheFreshBoundIsNotCarried(t *testing.T) {
	w := newWorld(t)
	w.workerBelow(t)
	in := w.input(t)
	in.Now = func() time.Time { return fixedNow().Add(proto.ModelVerdictFresh + time.Millisecond) }
	v, err := Read(t.Context(), w.admin, in)
	if err != nil {
		t.Fatal(err)
	}
	if len(v.Verdicts) != 0 {
		t.Fatalf("verdicts past the bound = %v, want none", v.Verdicts)
	}
}

func TestAVerdictEventOfASeatTheRosterDoesNotAcceptIsCountedAndDecidesNothing(t *testing.T) {
	events := []json.RawMessage{
		verdictEvent(t, 2, vOther, 3_000, "below"),
		verdictEvent(t, 1, vSeatA, 2_000, "ok"),
	}
	got, refused := verdictsIn(events, vAccepted, nil, 1_000)
	if !maps.Equal(got, map[string]string{"seat-a": "ok"}) || refused != 1 {
		t.Fatalf("verdicts %v, refused %d, want seat-a ok and one refused", got, refused)
	}
}

// Only a roster member the roster gives no class is quiet: a parked seat is, and a probe, which has no
// business posting a verdict, is not.
func TestOnlyARosterMemberWithNoClassIsQuiet(t *testing.T) {
	w := newWorld(t)
	in := w.input(t)
	r := &reader{a: w.admin, in: in, server: in.Team.ServerName}
	roster := r.derived()
	if roster == nil {
		t.Fatal("the roster file does not make a roster")
	}
	parked, probe := "@parked:"+in.Team.ServerName, "@probe:"+in.Team.ServerName
	roster.Members[parked] = proto.RosterMember{Role: proto.RoleWorker, Parked: true}
	roster.Members[probe] = proto.RosterMember{Role: proto.RoleProbe}
	accepted, quiet, err := classify(*roster, in.Team.ServerName)
	if err != nil {
		t.Fatal(err)
	}
	if !quiet[parked] || quiet[probe] || len(accepted) == 0 {
		t.Fatalf("quiet = %v, accepted = %v: want the parked seat quiet and the probe not", quiet, accepted)
	}
}

// The view carries the roster's own role of each agent member by handle, so a consumer that must tell
// a suspended seat from a worker (the record's role says worker for both) can; a human is no member
// and the roster's own spelling is kept, known or not.
func TestRolesOfIsTheRostersOwnRolePerAgentHandle(t *testing.T) {
	const server = "host.example"
	roster := proto.Roster{
		Humans: []string{"@ann:" + server},
		Members: map[string]proto.RosterMember{
			"@web.2+box.lxc:" + server: {Role: proto.RoleWorker},
			"@web.3+box.lxc:" + server: {Role: proto.RoleSuspended},
			"@web.4+box.lxc:" + server: {Role: proto.RoleReviewer, Parked: true},
		},
	}
	got, err := rolesOf(roster, server)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"web.2+box.lxc": proto.RoleWorker, "web.3+box.lxc": proto.RoleSuspended, "web.4+box.lxc": proto.RoleReviewer}
	if !maps.Equal(got, want) {
		t.Fatalf("roles = %v, want %v", got, want)
	}
	roster.Members["@probe:"+server] = proto.RosterMember{Role: proto.RoleProbe}
	if got, err := rolesOf(roster, server); err != nil || !maps.Equal(got, want) {
		t.Fatalf("a probe that is no agent handle changed the roles to %v (%v): classify passes it over, and so does this", got, err)
	}
	roster.Members["@not-a-handle:"+server] = proto.RosterMember{Role: proto.RoleWorker}
	if _, err := rolesOf(roster, server); err == nil {
		t.Fatal("a worker that is no agent handle was passed over: a roster that cannot be read is no reading")
	}
	if _, _, err := classify(roster, server); err == nil {
		t.Fatal("classify passed over the same member: the two readers must fail on the same domain")
	}
}

// After a read the view holds the roster's own role of each agent member, the same roster the verdicts
// are read against: were it left out, every seat would read no role and the team would be told of none.
func TestTheViewCarriesTheRostersRolesAfterARead(t *testing.T) {
	w := newWorld(t)
	got := w.read(t).Roles
	if got[worker] != proto.RoleWorker || got[coord] != proto.RoleCoordinator {
		t.Fatalf("roles = %v, want the worker %s a worker and the coordinator %s a coordinator", got, worker, coord)
	}
}

// A roster member the roster gives no class (a suspended seat, whose link goes on posting, or a parked
// one) decides nothing and is not counted as a sender the roster does not know: counting it would keep
// a problem on the view for as long as that seat runs.
func TestAVerdictEventOfARosterMemberThatIsNotAcceptedIsQuietAndDecidesNothing(t *testing.T) {
	events := []json.RawMessage{
		verdictEvent(t, 2, vOther, 3_000, "below"),
		verdictEvent(t, 1, vSeatA, 2_000, "ok"),
	}
	got, refused := verdictsIn(events, vAccepted, map[string]bool{vOther: true}, 1_000)
	if !maps.Equal(got, map[string]string{"seat-a": "ok"}) || refused != 0 {
		t.Fatalf("verdicts %v, refused %d, want seat-a ok and none refused", got, refused)
	}
}
