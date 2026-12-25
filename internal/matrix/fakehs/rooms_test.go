package fakehs

import (
	"net/url"
	"strings"
	"testing"
)

func text(t *testing.T, v any) string {
	t.Helper()
	s, ok := v.(string)
	if !ok {
		t.Fatalf("not a string: %v", v)
	}
	return s
}

func TestCreateRoomInvitesAndRefusesUnknownInvitees(t *testing.T) {
	tm := newTeam(t)
	created := tm.ok(tm.call(tm.admin, "POST", "/_matrix/client/v3/createRoom", nil, map[string]any{
		"invite": []any{tm.outsider},
	}))
	side := "/_matrix/client/v3/rooms/" + q(text(t, created["room_id"])) + "/join"
	tm.ok(tm.call(tm.outsider, "POST", side, nil, map[string]any{}))
	tm.refused(tm.call(tm.admin, "POST", "/_matrix/client/v3/createRoom", nil, map[string]any{
		"invite": []any{"@ghost:" + teamServerName},
	}), 404, "M_NOT_FOUND", "User not found.")
	tm.refused(tm.call(tm.admin, "POST", tm.roomPath("invite"), nil, map[string]any{"user_id": tm.agent}),
		403, "M_FORBIDDEN", "cannot invite user that is joined or banned")
	tm.refused(tm.call(tm.outsider, "POST", tm.roomPath("invite"), nil, map[string]any{"user_id": tm.agent}),
		403, "M_FORBIDDEN", "sender is not joined to the room")
}

func TestCreateRoomBeyondTheModelIsUnmodelled(t *testing.T) {
	for name, body := range map[string]map[string]any{
		"unknown key":   {"creation_content": map[string]any{}},
		"version":       {"room_version": "11"},
		"bad state":     {"initial_state": []any{"x"}},
		"bad invite":    {"invite": "x"},
		"state no type": {"initial_state": []any{map[string]any{"content": map[string]any{}}}},
		"bad override":  {"power_level_content_override": "x"},
	} {
		t.Run(name, func(t *testing.T) {
			tm := newTeam(t)
			got := tm.call(tm.admin, "POST", "/_matrix/client/v3/createRoom", nil, body)
			if got.status != 500 || tm.s.CheckModelled() == nil {
				t.Fatalf("answered %d %v", got.status, got.obj)
			}
		})
	}
}

func TestEventsCarryTheirOwnTransactionIDOnly(t *testing.T) {
	tm := newTeam(t)
	id := text(t, tm.ok(tm.send(tm.agent, "own", map[string]any{"body": "x"}))["event_id"])
	got := tm.ok(tm.call(tm.other, "GET", tm.roomPath("event/"+q(id)), nil, nil))
	unsigned, isObj := got["unsigned"].(map[string]any)
	if !isObj || unsigned["transaction_id"] != nil || got["room_id"] != tm.room {
		t.Fatalf("another member sees %v", got)
	}
	tm.refused(tm.call(tm.agent, "GET", tm.roomPath("event/%24nope"), nil, nil), 404, "M_NOT_FOUND", "Event not found.")
	tm.refused(tm.call(tm.outsider, "GET", tm.roomPath("state"), nil, nil), 403, "M_FORBIDDEN", "permission to view")
	tm.refused(tm.call(tm.agent, "GET", tm.roomPath("state/teamchat.nothing/"), nil, nil), 404, "M_NOT_FOUND", "Event not found.")
}

// GET /context with limit 0 names the event and gives a token that reads on from it: a forward read
// from `end` holds the events after the event named and not the event. The shape is the
// specification's; H4 recorded no context exchange, so it is not Tuwunel's recorded one. An event
// the user cannot see, or that does not exist, is 404 as for GET /event.
func TestAContextLookupGivesAPlaceToReadOnFrom(t *testing.T) {
	tm := newTeam(t)
	first := text(t, tm.ok(tm.send(tm.agent, "one", map[string]any{"msgtype": "m.text", "body": "one"}))["event_id"])
	second := text(t, tm.ok(tm.send(tm.agent, "two", map[string]any{"msgtype": "m.text", "body": "two"}))["event_id"])
	third := text(t, tm.ok(tm.send(tm.agent, "three", map[string]any{"msgtype": "m.text", "body": "three"}))["event_id"])
	got := tm.ok(tm.call(tm.agent, "GET", tm.roomPath("context/"+q(second)), url.Values{"limit": {"0"}}, nil))
	event, isObj := got["event"].(map[string]any)
	if !isObj || event["event_id"] != second {
		t.Fatalf("the context holds the event %v, want %s", got["event"], second)
	}
	end := text(t, got["end"])
	page := tm.ok(tm.call(tm.agent, "GET", tm.roomPath("messages"), url.Values{"dir": {"f"}, "from": {end}, "limit": {"10"}}, nil))
	chunk, isList := page["chunk"].([]any)
	if !isList {
		t.Fatalf("the page has no chunk: %v", page)
	}
	var ids []string
	for _, c := range chunk {
		if ev, ok := c.(map[string]any); ok && ev["type"] == "m.room.message" {
			ids = append(ids, text(t, ev["event_id"]))
		}
	}
	if len(ids) != 1 || ids[0] != third {
		t.Fatalf("a forward read from the context's end gave %v, want only %s (not %s or %s)", ids, third, first, second)
	}
	tm.refused(tm.call(tm.agent, "GET", tm.roomPath("context/%24nope"), url.Values{"limit": {"0"}}, nil), 404, "M_NOT_FOUND", "Event not found.")
	tm.refused(tm.call(tm.outsider, "GET", tm.roomPath("context/"+q(second)), url.Values{"limit": {"0"}}, nil), 404, "M_NOT_FOUND", "Event not found.")
}

// Tuwunel 1.9.4 (src/api/client/room/event.rs) answers an event a user cannot see 404
// M_NOT_FOUND, as it does an event that does not exist, never 403: an invited member that has
// not joined, and a stranger, are told the event is not there.
func TestAnEventAUserCannotSeeIsNotFound(t *testing.T) {
	tm := newTeam(t)
	id := text(t, tm.ok(tm.send(tm.agent, "seen", map[string]any{"body": "x"}))["event_id"])
	tm.refused(tm.call(tm.outsider, "GET", tm.roomPath("event/"+q(id)), nil, nil), 404, "M_NOT_FOUND", "Event not found.")
	tm.ok(tm.call(tm.admin, "POST", tm.roomPath("invite"), nil, map[string]any{"user_id": tm.outsider}))
	tm.refused(tm.call(tm.outsider, "GET", tm.roomPath("event/"+q(id)), nil, nil), 404, "M_NOT_FOUND", "Event not found.")
	tm.ok(tm.call(tm.outsider, "POST", tm.roomPath("join"), nil, map[string]any{}))
	if got := tm.ok(tm.call(tm.outsider, "GET", tm.roomPath("event/"+q(id)), nil, nil)); got["event_id"] != id {
		t.Fatalf("a joined member reads %v", got)
	}
}

// Tuwunel 1.9.4 (src/api/client/send.rs check_nested_thread, MSC3440) refuses a thread rooted
// at an event whose content names a rel_type, an edit or a thread post, 400 M_UNKNOWN; a thread
// on a plain event, and a plain reply to the edit, are sent.
func TestAThreadRootedAtAnEventWithARelationIsRefused(t *testing.T) {
	tm := newTeam(t)
	plain := text(t, tm.ok(tm.send(tm.human, "plain", map[string]any{"msgtype": "m.text", "body": "x"}))["event_id"])
	edit := text(t, tm.ok(tm.send(tm.human, "edit", map[string]any{
		"msgtype": "m.text", "body": "* y", "m.new_content": map[string]any{"msgtype": "m.text", "body": "y"},
		"m.relates_to": map[string]any{"rel_type": "m.replace", "event_id": plain},
	}))["event_id"])
	threaded := func(root string) map[string]any {
		return map[string]any{"msgtype": "m.text", "body": "z", "m.relates_to": map[string]any{
			"rel_type": "m.thread", "event_id": root, "is_falling_back": true, "m.in_reply_to": map[string]any{"event_id": root},
		}}
	}
	tm.refused(tm.send(tm.agent, "on-edit", threaded(edit)), 400, "M_UNKNOWN", "Cannot start threads from an event with a relation.")
	inThread := text(t, tm.ok(tm.send(tm.agent, "on-plain", threaded(plain)))["event_id"])
	tm.refused(tm.send(tm.agent, "on-thread-post", threaded(inThread)), 400, "M_UNKNOWN", "Cannot start threads from an event with a relation.")
	tm.ok(tm.send(tm.agent, "reply-to-edit", map[string]any{
		"msgtype": "m.text", "body": "r", "m.relates_to": map[string]any{"m.in_reply_to": map[string]any{"event_id": edit}},
	}))
}

func TestRedactingAStateEventIsUnmodelled(t *testing.T) {
	tm := newTeam(t)
	id := text(t, tm.ok(tm.putState(tm.admin, "m.room.topic", "", map[string]any{"topic": "y"}))["event_id"])
	got := tm.call(tm.admin, "PUT", tm.roomPath("redact/"+q(id)+"/r"), nil, map[string]any{})
	if got.status != 500 || !strings.Contains(text(t, got.obj["error"]), "redacting a state event") {
		t.Fatalf("answered %d %v", got.status, got.obj)
	}
	tm.refused(tm.call(tm.admin, "PUT", tm.roomPath("redact/%24nope/r2"), nil, map[string]any{}), 404, "M_NOT_FOUND", "Event not found.")
}

func TestJoinTwiceAddsNoEvent(t *testing.T) {
	tm := newTeam(t)
	before := tm.ok(tm.call(tm.agent, "GET", tm.roomPath("state/m.room.member/"+q(tm.agent)), url.Values{"format": {"event"}}, nil))
	tm.ok(tm.call(tm.agent, "POST", tm.roomPath("join"), nil, map[string]any{}))
	after := tm.ok(tm.call(tm.agent, "GET", tm.roomPath("state/m.room.member/"+q(tm.agent)), url.Values{"format": {"event"}}, nil))
	if before["event_id"] != after["event_id"] {
		t.Fatalf("a second join replaced %v with %v", before, after)
	}
	tm.refused(tm.call(tm.agent, "POST", "/_matrix/client/v3/rooms/%21nope/join", nil, map[string]any{}), 404, "M_NOT_FOUND", "Room not found.")
}

func TestABannedMemberCannotJoinARestrictedRoom(t *testing.T) {
	tm := newTeam(t)
	created := tm.ok(tm.call(tm.admin, "POST", "/_matrix/client/v3/createRoom", nil, map[string]any{
		"initial_state": []any{map[string]any{"type": "m.room.join_rules", "content": map[string]any{
			"join_rule": "restricted", "allow": []any{"junk", map[string]any{"type": "m.room_membership", "room_id": "!gone"}},
		}}},
	}))
	side := "/_matrix/client/v3/rooms/" + q(text(t, created["room_id"]))
	tm.refused(tm.call(tm.agent, "POST", side+"/join", nil, map[string]any{}), 403, "M_FORBIDDEN", "not invited")
}

func TestPowerLevelsThatAreNotNumbersAreUnmodelled(t *testing.T) {
	tm := newTeam(t)
	levels := teamLevels(tm.human)
	levels["users_default"] = "lots"
	tm.ok(tm.putState(tm.admin, "m.room.power_levels", "", levels))
	got := tm.send(tm.agent, "x", map[string]any{"body": "x"})
	if got.status != 500 || tm.s.CheckModelled() == nil {
		t.Fatalf("answered %d %v", got.status, got.obj)
	}
}
