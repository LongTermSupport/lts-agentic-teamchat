package apply

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-teamchat/matrix"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// Plan 00024 Task 1.11: only a kit of proto.KitDropsRoomSeat or later keeps the room seat's text
// from being shown as a peer's, so the run that first declares the channel is refused while a
// member that would read main has not said, freshly, that it runs one.

// announceKit has handle join main and the meta room and post a kit announce of level there.
func (w *world) announceKit(t *testing.T, ids proto.RoomIDs, handle string, level int) {
	t.Helper()
	token, err := w.srv.MintToken(user(handle))
	if err != nil {
		t.Fatal(err)
	}
	c, err := w.admin.WithToken(token)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	for _, room := range []string{ids.Main, ids.Meta} {
		if _, err := c.Join(t.Context(), room); err != nil {
			t.Fatalf("%s joins %s: %v", handle, room, err)
		}
	}
	content := `{"msgtype":"m.notice","body":"kit announce","m.mentions":{},` +
		`"teamchat.kit_announce":{"v":1,"kit":` + strconv.Itoa(level) + `}}`
	_, err = c.Send(t.Context(), ids.Meta, proto.MessageType, "", json.RawMessage(content))
	if err != nil {
		t.Fatalf("%s announces: %v", handle, err)
	}
}

// beforeTheChannel is a team applied with no channel, its coordinator, a worker and the three comms
// accounts enrolled and invited, and the channel then approved and not yet applied.
func beforeTheChannel(t *testing.T) (*world, proto.RoomIDs) {
	t.Helper()
	w := newWorld(t)
	w.applied(t, teamDoc())
	w.addMember(t, coord, enrolled())
	w.addMember(t, other, enrolled())
	for _, h := range []string{mailReader, mailSender, mailSeat} {
		w.srv.AddUser(h, "pw", false)
		w.addMember(t, h, enrolled())
	}
	s := w.file(t)
	s.roster.Coordinator = coord
	if err := s.saveRoster(); err != nil {
		t.Fatal(err)
	}
	res := w.applied(t, teamDoc())
	w.approve(t, input(t, commsDoc()))
	return w, res.Rooms
}

// refusedForKits is the channel's apply, which must be refused naming exactly behind and must leave
// the mail rooms unmade.
func (w *world) refusedForKits(t *testing.T, deps Deps, behind []string) {
	t.Helper()
	_, err := Run(t.Context(), deps, input(t, commsDoc()))
	e, ok := errors.AsType[*Error](err)
	if !ok || !e.Drift {
		t.Fatalf("err = %v, want a drift refusal", err)
	}
	if !strings.Contains(err.Error(), "comms is approved, not applied: refused at apply, ") {
		t.Errorf("the refusal does not say the channel is not applied: %v", err)
	}
	for _, h := range []string{coord, other, mailReader, mailSender, mailSeat} {
		if got, want := strings.Contains(err.Error(), h), slices.Contains(behind, h); got != want {
			t.Errorf("the refusal names %s: %t, want %t: %v", h, got, want, err)
		}
	}
	if ids := w.file(t).rooms; ids.MailIn != "" || ids.MailOut != "" {
		t.Errorf("a refused channel made the mail rooms: %+v", ids)
	}
}

func TestAChannelIsRefusedWhileNoMemberHasAnnounced(t *testing.T) {
	w, _ := beforeTheChannel(t)
	w.refusedForKits(t, w.deps(), []string{coord, other})
}

func TestAChannelIsRefusedWhileAMemberRunsAnEarlierKit(t *testing.T) {
	w, ids := beforeTheChannel(t)
	w.announceKit(t, ids, coord, proto.KitDropsRoomSeat)
	w.announceKit(t, ids, other, proto.KitDropsRoomSeat-1)
	w.refusedForKits(t, w.deps(), []string{other})
}

// The newest announce is the run the member is on: a later, earlier kit undoes one before it.
func TestAMemberPutBackOnAnEarlierKitIsBehind(t *testing.T) {
	w, ids := beforeTheChannel(t)
	w.announceKit(t, ids, coord, proto.KitDropsRoomSeat)
	w.announceKit(t, ids, other, proto.KitDropsRoomSeat)
	w.announceKit(t, ids, other, proto.KitDropsRoomSeat-1)
	w.refusedForKits(t, w.deps(), []string{other})
}

func TestAChannelIsRefusedWhenTheAnnouncesAreStale(t *testing.T) {
	w, ids := beforeTheChannel(t)
	w.announceKit(t, ids, coord, proto.KitDropsRoomSeat)
	w.announceKit(t, ids, other, proto.KitDropsRoomSeat)
	deps := w.deps()
	deps.Now = func() time.Time { return fixedNow().Add(proto.KitAnnounceFresh + time.Minute) }
	w.refusedForKits(t, deps, []string{coord, other})
}

// A parked member says nothing and may come back on any kit, so it blocks the channel too.
func TestAChannelIsRefusedForAParkedMember(t *testing.T) {
	w, ids := beforeTheChannel(t)
	w.announceKit(t, ids, coord, proto.KitDropsRoomSeat)
	parked := enrolled()
	parked.State = MemberParked
	w.addMember(t, other, parked)
	w.refusedForKits(t, w.deps(), []string{other})
}

// A member operation while the channel waits converges the team without it, so the way through, a
// seat removed, is open and no channel is made behind the check.
func TestAMemberOperationDoesNotMakeAWaitingChannel(t *testing.T) {
	w, _ := beforeTheChannel(t)
	team := input(t, commsDoc()).Team
	r := newRun(w.deps(), team, OpMemberRetire)
	if err := r.files.load(); err != nil {
		t.Fatal(err)
	}
	if err := r.converge(t.Context(), StepRooms); err != nil {
		t.Fatalf("converge: %v", err)
	}
	if ids := w.file(t).rooms; ids.MailIn != "" || ids.MailOut != "" {
		t.Errorf("a member operation made the mail rooms: %+v", ids)
	}
}

// Once the mail rooms are made the channel is not newly declared, and a member that has gone quiet
// does not stop the team's later applies.
func TestAChannelAlreadyMadeIsNotCheckedAgain(t *testing.T) {
	w, ids := beforeTheChannel(t)
	w.announceKit(t, ids, coord, proto.KitDropsRoomSeat)
	w.announceKit(t, ids, other, proto.KitDropsRoomSeat)
	res := w.run(t, input(t, commsDoc()))
	if res.Rooms.MailIn == "" || res.Rooms.MailOut == "" {
		t.Fatalf("rooms %+v: the mail rooms were not made", res.Rooms)
	}
	deps := w.deps()
	deps.Now = func() time.Time { return fixedNow().Add(24 * time.Hour) }
	if _, err := Run(t.Context(), deps, input(t, commsDoc())); err != nil {
		t.Fatalf("a later run of an applied channel: %v", err)
	}
}

// A member that is neither enrolled nor parked is not on the team: retiring a seat that will not
// run is the way through.
func TestARetiredMemberDoesNotBlockTheChannel(t *testing.T) {
	w, ids := beforeTheChannel(t)
	w.announceKit(t, ids, coord, proto.KitDropsRoomSeat)
	retired := enrolled()
	retired.State = MemberRetired
	w.addMember(t, other, retired)
	res := w.run(t, input(t, commsDoc()))
	if res.Rooms.MailIn == "" {
		t.Fatalf("rooms %+v: the channel was not made", res.Rooms)
	}
}

// pages is a pager over fixed pages, the first read with no token and each later one with the
// token the one before it gave.
type pages [][]json.RawMessage

func (p pages) Messages(
	_ context.Context, _ string, req matrix.MessagesRequest,
) (matrix.MessagesPage, error) {
	at := 0
	if req.From != "" {
		var err error
		if at, err = strconv.Atoi(req.From); err != nil {
			return matrix.MessagesPage{}, err
		}
	}
	page := matrix.MessagesPage{Chunk: p[at]}
	if at+1 < len(p) {
		page.End = strconv.Itoa(at + 1)
	}
	return page, nil
}

// An event that does not parse (a number that is not an integer) is passed over, and an announce on
// a later page than the first still counts.
func TestAnnouncedReadsPastWhatDoesNotParseAndOntoTheNextPage(t *testing.T) {
	const sender = "@seat:host.example"
	unparsed := json.RawMessage(
		`{"origin_server_ts":20,"sender":"@x:host.example","content":{"n":1.5}}`)
	announce := json.RawMessage(`{"origin_server_ts":10,"sender":"` + sender + `","content":` +
		`{"msgtype":"m.notice","body":"kit announce","m.mentions":{},` +
		`"teamchat.kit_announce":{"v":1,"kit":2}}}`)
	got, err := Announced(t.Context(), pages{{unparsed}, {announce}}, "!meta", 5, matrix.NoPageCap)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[sender] != 2 {
		t.Errorf("announced %v, want %s at 2", got, sender)
	}
}
