package view

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// Plan 00002 Task 1.10 (DESIGN.md OQ5): a team rests when the newest post in its main room that
// is not a receipt, a notice or the admin's own is a coordinator's wind-down or shut-down ping.
// Any later post of a human or of an agent ends the rest; a team never wound down never rests.

type postN int

// event is one main-room event as the homeserver gives it.
func (w *world) event(t *testing.T, n postN, sender string, content json.RawMessage) json.RawMessage {
	t.Helper()
	raw, err := json.Marshal(map[string]any{
		"type": proto.MessageType, "event_id": fmt.Sprintf("$%043d", int(n)), "sender": sender,
		"origin_server_ts": 1_000 + int64(n), "content": content,
	})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// coordPing is the content of a ping of verb that the coordinator composes, to the worker.
func (w *world) coordPing(t *testing.T, verb string) json.RawMessage {
	t.Helper()
	r := &reader{in: w.input(t)}
	r.server = r.in.Team.ServerName
	roster := r.derived()
	if roster == nil {
		t.Fatal("the roster file does not make a roster")
	}
	out, err := proto.Composer{Server: r.server, Self: proto.UserID(coord, r.server), Roster: *roster}.Ping(proto.Ping{Verb: verb, To: []string{proto.UserID(worker, r.server)}}, "", "")
	if err != nil {
		t.Fatalf("the coordinator composes a %s ping: %v", verb, err)
	}
	return out.Content.Compact()
}

func (w *world) textFrom(t *testing.T) json.RawMessage {
	t.Helper()
	return json.RawMessage(`{"msgtype":"m.text","body":"hello"}`)
}

// restsOver says whether events, newest first, leave the team resting.
func (w *world) restsOver(t *testing.T, events ...json.RawMessage) (bool, error) {
	t.Helper()
	r := &reader{in: w.input(t)}
	r.server = r.in.Team.ServerName
	r.roster = r.derived()
	if r.roster == nil {
		t.Fatal("the roster file does not make a roster")
	}
	rests, _, err := r.restingIn(events)
	return rests, err
}

func TestARestingTeamIsOneWhoseNewestRealPostIsAWindDown(t *testing.T) {
	w := newWorldOf(t, nil, withStandby)
	server := w.input(t).Team.ServerName
	id := func(h string) string { return proto.UserID(h, server) }
	alice := id("alice")
	admin := proto.AdminID(server)
	notice := json.RawMessage(`{"msgtype":"m.notice","body":"x","teamchat.notice":{"v":1,"event":"added","subject":"` + id(worker) + `"}}`)
	for name, tc := range map[string]struct {
		events []json.RawMessage // newest first
		want   bool
	}{
		"no post at all":            {nil, false},
		"a coordinator's wind-down": {[]json.RawMessage{w.event(t, 1, id(coord), w.coordPing(t, proto.VerbWindDown))}, true},
		"a coordinator's shut-down": {[]json.RawMessage{w.event(t, 1, id(coord), w.coordPing(t, proto.VerbShutDown))}, true},
		"a human after it": {[]json.RawMessage{
			w.event(t, 2, alice, w.textFrom(t)), w.event(t, 1, id(coord), w.coordPing(t, proto.VerbWindDown)),
		}, false},
		"an agent after it": {[]json.RawMessage{
			w.event(t, 2, id(worker), w.textFrom(t)), w.event(t, 1, id(coord), w.coordPing(t, proto.VerbWindDown)),
		}, false},
		"another ping after it": {[]json.RawMessage{
			w.event(t, 2, id(coord), w.coordPing(t, proto.VerbHalt)), w.event(t, 1, id(coord), w.coordPing(t, proto.VerbWindDown)),
		}, false},
		"the admin's notice after it": {[]json.RawMessage{
			w.event(t, 2, admin, notice), w.event(t, 1, id(coord), w.coordPing(t, proto.VerbWindDown)),
		}, true},
		"a member's notice after it": {[]json.RawMessage{
			w.event(t, 2, id(worker), notice), w.event(t, 1, id(coord), w.coordPing(t, proto.VerbWindDown)),
		}, true},
		"a sender the roster does not know after it": {[]json.RawMessage{
			w.event(t, 2, id("stranger.9+desk.podman"), w.textFrom(t)), w.event(t, 1, id(coord), w.coordPing(t, proto.VerbWindDown)),
		}, true},
		"a human, then a wind-down, then a human": {[]json.RawMessage{
			w.event(t, 3, alice, w.textFrom(t)), w.event(t, 2, id(coord), w.coordPing(t, proto.VerbWindDown)), w.event(t, 1, alice, w.textFrom(t)),
		}, false},
		"a team never wound down": {[]json.RawMessage{w.event(t, 1, alice, w.textFrom(t)), w.event(t, 2, id(worker), w.textFrom(t))}, false},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := w.restsOver(t, tc.events...)
			if err != nil || got != tc.want {
				t.Fatalf("rests = %v, %v; want %v", got, err, tc.want)
			}
		})
	}
}

// A wind-down a worker posts is no wind-down: every receiver drops it, so it neither rests the
// team nor ends a rest that was there.
func TestAWorkersWindDownIsNoWindDown(t *testing.T) {
	w := newWorldOf(t, nil, withStandby)
	server := w.input(t).Team.ServerName
	id := func(h string) string { return proto.UserID(h, server) }
	forged := w.event(t, 2, id(worker), json.RawMessage(`{"msgtype":"m.notice","body":"x","teamchat.ping":{"v":1,"verb":"wind-down","to":[]}}`))
	if got, err := w.restsOver(t, forged); err != nil || got {
		t.Fatalf("a worker's wind-down alone: rests = %v, %v; want not resting", got, err)
	}
	if got, err := w.restsOver(t, forged, w.event(t, 1, id(coord), w.coordPing(t, proto.VerbWindDown))); err != nil || !got {
		t.Fatalf("a worker's wind-down after a coordinator's: rests = %v, %v; want still resting", got, err)
	}
}

// The view reads the main room itself: a coordinator's wind-down rests the team, a post after it
// ends the rest, and a team that declares no standby is not read at all.
func TestTheViewSaysWhetherTheTeamRests(t *testing.T) {
	w := newWorldOf(t, nil, withStandby)
	say := func(handle string, content json.RawMessage) {
		t.Helper()
		c := w.seat(t, handle)
		if _, err := c.Join(t.Context(), w.rooms.Main); err != nil {
			t.Fatalf("%s joins main: %v", handle, err)
		}
		if _, err := c.Send(t.Context(), w.rooms.Main, proto.MessageType, "", content); err != nil {
			t.Fatalf("%s posts: %v", handle, err)
		}
	}
	resting := func() bool {
		t.Helper()
		facts := w.read(t).Standby
		if facts == nil {
			t.Fatal("a team that declares a standby has no standby facts")
		}
		return facts.Resting
	}
	if resting() {
		t.Fatal("a team never wound down rests")
	}
	say(coord, w.coordPing(t, proto.VerbWindDown))
	if !resting() {
		t.Fatal("a team whose newest post is the coordinator's wind-down does not rest")
	}
	say(worker, w.textFrom(t))
	if resting() {
		t.Fatal("a worker's post did not end the rest")
	}
	plain := newWorld(t)
	say2 := plain.seat(t, coord)
	if _, err := say2.Join(t.Context(), plain.rooms.Main); err != nil {
		t.Fatal(err)
	}
	if _, err := say2.Send(t.Context(), plain.rooms.Main, proto.MessageType, "", plain.coordPing(t, proto.VerbWindDown)); err != nil {
		t.Fatal(err)
	}
	if plain.read(t).Standby != nil {
		t.Fatal("a team with no standby has standby facts")
	}
}

// An event that is no event (no sender, say) is the read's error: a read that cannot tell is
// never "not resting".
func TestAnUnreadableEventIsTheReadsError(t *testing.T) {
	w := newWorldOf(t, nil, withStandby)
	if _, err := w.restsOver(t, json.RawMessage(`{"type":"m.room.message"}`)); err == nil {
		t.Fatal("an event with no id, sender or content was read as a post")
	}
}
