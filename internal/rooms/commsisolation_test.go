package rooms

import (
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/matrix"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// memberOf is a member client signed in as id on the world's homeserver.
func (w *world) memberOf(t *testing.T, id string) *matrix.Client {
	t.Helper()
	token, err := w.srv.MintToken(id)
	if err != nil {
		t.Fatal(err)
	}
	c, err := matrix.NewMember(matrix.Config{BaseURL: w.srv.URL(), Token: token, Clock: noWait{}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	return c
}

// refusedByTheServer is whether err is the homeserver's refusal (forbidden), not a transport failure
// or an unknown room, so a refusal for another reason cannot stand for this one.
func refusedByTheServer(err error) bool {
	apiErr, ok := errors.AsType[*matrix.Error](err)
	return ok && apiErr.Status == http.StatusForbidden && apiErr.Errcode == "M_FORBIDDEN"
}

// Plan 00024: the reader and the sender each belong to one room and to no other. Against the
// homeserver, once the rooms are converged: the reader joins mail-in and is refused every other
// room, to join and to post in; the sender likewise with mail-out. A room that is not theirs is
// refused whether it is one of the team's or the other comms room.
func TestTheReaderAndTheSenderCanJoinAndPostInNoRoomButTheirOwn(t *testing.T) {
	w := commsWorld(t)
	ids := w.converged(t)
	every := slices.Concat(ids.List(), []proto.PurposeRoom{{Purpose: proto.PurposeMailIn, ID: ids.MailIn}, {Purpose: proto.PurposeMailOut, ID: ids.MailOut}})
	if len(every) != 6 {
		t.Fatalf("the case judges %d rooms, want the team's four and the two mail rooms", len(every))
	}
	for _, room := range every {
		if room.ID == "" {
			t.Fatalf("the converged world has no %s room, so the case would judge fewer rooms than it names", room.Purpose)
		}
	}
	for _, c := range []struct{ name, account, own string }{
		{"the reader", reader, ids.MailIn},
		{"the sender", sender, ids.MailOut},
	} {
		client := w.memberOf(t, c.account)
		if _, err := client.Join(t.Context(), c.own); err != nil {
			t.Fatalf("%s could not join its own room: %v", c.name, err)
		}
		for _, room := range every {
			if room.ID != c.own {
				expectRefusedJoinAndPost(t, client, c.name, room)
			}
		}
		joined, err := client.JoinedRooms(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if len(joined) != 1 || joined[0] != c.own {
			t.Errorf("%s is in %v, want only %s", c.name, joined, c.own)
		}
	}
}

// expectRefusedJoinAndPost fails unless the server refuses name's join of room and its post in it.
func expectRefusedJoinAndPost(t *testing.T, client *matrix.Client, name string, room proto.PurposeRoom) {
	t.Helper()
	if _, err := client.Join(t.Context(), room.ID); !refusedByTheServer(err) {
		t.Errorf("%s was not refused by the server joining the %s room: %v", name, room.Purpose, err)
	}
	txn, err := matrix.NewTxnID()
	if err != nil {
		t.Fatal(err)
	}
	body, err := json.Marshal(map[string]string{"msgtype": "m.text", "body": "x"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.Send(t.Context(), room.ID, proto.MessageType, txn, body); !refusedByTheServer(err) {
		t.Errorf("%s was not refused by the server posting in the %s room: %v", name, room.Purpose, err)
	}
}
