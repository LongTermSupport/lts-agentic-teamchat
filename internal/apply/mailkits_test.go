package apply

import (
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// Plan 00024 Task 1.6: only a kit of proto.KitDropsRoomSeat or later keeps the room seat's text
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
