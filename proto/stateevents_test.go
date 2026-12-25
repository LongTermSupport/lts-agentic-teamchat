package proto

import (
	"encoding/json"
	"reflect"
	"testing"
)

// StateEvents reads a room's state as the trust checks take it; an event that does not read is
// left out, so the checks find what is missing.
func TestStateEvents(t *testing.T) {
	raw := []json.RawMessage{
		json.RawMessage(`{"type":"m.room.create","state_key":"","sender":"@admin:s","event_id":"$a","content":{"room_version":"12"}}`),
		json.RawMessage(`not json`),
		json.RawMessage(`[]`),
		json.RawMessage(`{"type":"m.room.member","state_key":"@x:s","sender":"@x:s","content":{}}`),
		json.RawMessage(`{"type":"m.room.member","state_key":"@x:s","sender":"@x:s","event_id":"$b","content":"no"}`),
		json.RawMessage(`{"type":"m.room.member","state_key":1,"sender":"@x:s","event_id":"$b","content":{}}`),
		json.RawMessage(`{"type":"m.room.member","state_key":"@x:s","sender":"@x:s","event_id":"$c","content":{"membership":"join"}}`),
	}
	got := StateEvents(raw)
	if len(got) != 2 {
		t.Fatalf("read %d events, want 2: %+v", len(got), got)
	}
	want := StateEvent{Type: CreateType, StateKey: "", Sender: "@admin:s", EventID: "$a", Content: Obj(M("room_version", Str("12")))}
	if got[0].Type != want.Type || got[0].Sender != want.Sender || got[0].EventID != want.EventID || !got[0].Content.Equal(want.Content) {
		t.Errorf("first = %+v, want %+v", got[0], want)
	}
	if got[1].EventID != "$c" || got[1].StateKey != "@x:s" {
		t.Errorf("second = %+v", got[1])
	}
	if empty := StateEvents(nil); empty == nil || len(empty) != 0 {
		t.Errorf("StateEvents(nil) = %#v, want an empty list", empty)
	}
	if !reflect.DeepEqual(StateEvents(raw[1:3]), []StateEvent{}) {
		t.Error("unreadable events are not left out")
	}
}

// The roster mirror's age is judged by the homeserver's own stamp of the event, so a read of a room's
// state carries origin_server_ts when it is an integer; a state read that carries none, or one that
// is not an integer, leaves the stamp 0, which MirrorOf refuses as no stamp. An event whose stamp is a
// float does not parse at all under the strict reading and is left out, as any such event is.
func TestStateEventsCarryTheHomeserversStamp(t *testing.T) {
	raw := []json.RawMessage{
		json.RawMessage(`{"type":"t.a","state_key":"","sender":"@a:s","event_id":"$1","origin_server_ts":1760000000123,"content":{}}`),
		json.RawMessage(`{"type":"t.b","state_key":"","sender":"@a:s","event_id":"$2","content":{}}`),
		json.RawMessage(`{"type":"t.c","state_key":"","sender":"@a:s","event_id":"$3","origin_server_ts":"1760000000123","content":{}}`),
		json.RawMessage(`{"type":"t.d","state_key":"","sender":"@a:s","event_id":"$4","origin_server_ts":1.5,"content":{}}`),
	}
	got := StateEvents(raw)
	if len(got) != 3 {
		t.Fatalf("read %d events, want 3 (the float stamp's is left out)", len(got))
	}
	want := []int64{1_760_000_000_123, 0, 0}
	for i, ev := range got {
		if ev.OriginMS != want[i] {
			t.Errorf("event %s: stamp %d, want %d", ev.EventID, ev.OriginMS, want[i])
		}
	}
}
