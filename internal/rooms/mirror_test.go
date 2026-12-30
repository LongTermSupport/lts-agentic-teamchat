package rooms

import (
	"slices"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

var (
	reader   = proto.UserID("mailin.1+desk.podman", server)
	sender   = proto.UserID("mailout.2+desk.podman", server)
	roomSeat = proto.UserID("mailseat.3+desk.podman", server)
)

// commsWorld is newWorld with a declared comms channel: three more workers, the roster naming
// them as the reader, the sender and the room seat.
func commsWorld(t *testing.T) *world {
	t.Helper()
	w := newWorld(t)
	for _, id := range []string{reader, sender, roomSeat} {
		local, ok := proto.Localpart(id, server)
		if !ok {
			t.Fatalf("%s is not on %s", id, server)
		}
		w.srv.AddUser(local, "pw", false)
		w.team.Roster.Members[id] = proto.RosterMember{Role: proto.RoleWorker, HumanText: true}
	}
	w.team.Roster.Comms = proto.Comms{Reader: reader, Sender: sender, RoomSeat: roomSeat}
	return w
}

// converged is the world's rooms made.
func (w *world) converged(t *testing.T) proto.RoomIDs {
	t.Helper()
	rec := &recorder{}
	res, err := Converge(t.Context(), w.admin, rec, w.team, proto.RoomIDs{})
	if err != nil {
		t.Fatalf("Converge: %v", err)
	}
	return res.Rooms
}

// mirrorIn is the mirror the room holds, judged as the adapter does at nowMS.
func (w *world) mirrorIn(t *testing.T, roomID string, nowMS int64) (proto.Mirror, error) {
	t.Helper()
	raw, err := w.admin.RoomState(t.Context(), roomID)
	if err != nil {
		t.Fatalf("RoomState: %v", err)
	}
	state, err := parseState(raw)
	if err != nil {
		t.Fatalf("parseState: %v", err)
	}
	return proto.MirrorOf(state, server, nowMS, proto.MirrorBoundMS)
}

// Plan 00024: the admin writes the mirror in both comms rooms and in no other, each time it is
// asked to, with the acting coordinator and the declared humans of the roster it is given.
func TestTheMirrorIsWrittenInBothCommsRoomsAndNoOther(t *testing.T) {
	w := commsWorld(t)
	ids := w.converged(t)
	now := fixedNow().UnixMilli()
	if err := WriteMirror(t.Context(), w.admin, w.team, ids, now); err != nil {
		t.Fatalf("WriteMirror: %v", err)
	}
	for _, c := range []struct{ name, id string }{{"mail-in", ids.MailIn}, {"mail-out", ids.MailOut}} {
		got, err := w.mirrorIn(t, c.id, now)
		if err != nil {
			t.Errorf("%s holds no usable mirror: %v", c.name, err)
			continue
		}
		if got.Coordinator != coord || !slices.Equal(got.Humans, []string{alice, bob}) || got.WrittenMS != now {
			t.Errorf("%s mirror = %+v, want coordinator %s and humans %v written at %d", c.name, got, coord, []string{alice, bob}, now)
		}
	}
	for _, p := range ids.Known() {
		if p.Purpose == proto.PurposeMailIn || p.Purpose == proto.PurposeMailOut {
			continue
		}
		if _, err := w.mirrorIn(t, p.ID, now); err == nil {
			t.Errorf("the %s room holds a mirror, which only the comms rooms may", p.Purpose)
		}
	}
}

// A roster change reaches the mirror at the next write, and a write with nothing changed still
// writes: the heartbeat is the same call, and the homeserver's stamp of it is what the adapter ages.
func TestTheMirrorFollowsARosterChangeAndABeatRewritesIt(t *testing.T) {
	w := commsWorld(t)
	ids := w.converged(t)
	now := fixedNow().UnixMilli()
	if err := WriteMirror(t.Context(), w.admin, w.team, ids, now); err != nil {
		t.Fatal(err)
	}
	w.team.Roster.Rev++
	w.team.Roster.Humans = append(slices.Clone(w.team.Roster.Humans), carol)
	if err := WriteMirror(t.Context(), w.admin, w.team, ids, now+60_000); err != nil {
		t.Fatal(err)
	}
	got, err := w.mirrorIn(t, ids.MailOut, now)
	if err != nil {
		t.Fatal(err)
	}
	if got.Rev != w.team.Roster.Rev || !slices.Contains(got.Humans, carol) || got.WrittenMS != now+60_000 {
		t.Errorf("the mirror after a roster change = %+v", got)
	}
	// Nothing changed, a beat later: still rewritten, so its time moves.
	if err := WriteMirror(t.Context(), w.admin, w.team, ids, now+120_000); err != nil {
		t.Fatal(err)
	}
	beat, err := w.mirrorIn(t, ids.MailOut, now)
	if err != nil || beat.WrittenMS != now+120_000 {
		t.Errorf("the mirror after a beat = %+v, %v; want it rewritten at %d", beat, err, now+120_000)
	}
}

// A team with no comms channel has no mirror and no write: its rooms and traffic are as before.
func TestATeamWithNoChannelWritesNoMirror(t *testing.T) {
	w := newWorld(t)
	ids := w.converged(t)
	if err := WriteMirror(t.Context(), w.admin, w.team, ids, fixedNow().UnixMilli()); err != nil {
		t.Fatalf("WriteMirror of a team with no channel: %v", err)
	}
	for _, p := range ids.Known() {
		if _, err := w.mirrorIn(t, p.ID, fixedNow().UnixMilli()); err == nil {
			t.Errorf("the %s room of a team with no channel holds a mirror", p.Purpose)
		}
	}
}

// Fail fast: a declared channel whose rooms are not both known cannot be mirrored, and says so
// rather than writing to one room or none.
func TestAChannelWithAMissingRoomCannotBeMirrored(t *testing.T) {
	w := commsWorld(t)
	ids := w.converged(t)
	ids.MailOut = ""
	if err := WriteMirror(t.Context(), w.admin, w.team, ids, fixedNow().UnixMilli()); err == nil {
		t.Error("WriteMirror with no mail-out room written, want an error")
	}
	if _, err := w.mirrorIn(t, ids.MailIn, fixedNow().UnixMilli()); err == nil {
		t.Error("a mirror was written in mail-in although the channel could not be mirrored whole")
	}
}
