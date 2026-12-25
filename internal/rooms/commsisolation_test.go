package rooms

import (
	"encoding/json"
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

// Plan 00024: the reader and the sender each belong to one room and to no other. Against the
// homeserver, once the rooms are converged: the reader joins mail-in and is refused every other
// room, to join and to post in; the sender likewise with mail-out. A room that is not theirs is
// refused whether it is one of the team's or the other comms room.
func TestTheReaderAndTheSenderCanJoinAndPostInNoRoomButTheirOwn(t *testing.T) {
	w := commsWorld(t)
	ids := w.converged(t)
	for _, c := range []struct{ name, account, own string }{
		{"the reader", reader, ids.MailIn},
		{"the sender", sender, ids.MailOut},
	} {
		client := w.memberOf(t, c.account)
		if _, err := client.Join(t.Context(), c.own); err != nil {
			t.Fatalf("%s could not join its own room: %v", c.name, err)
		}
		for _, room := range append(ids.List(), proto.PurposeRoom{Purpose: proto.PurposeMailIn, ID: ids.MailIn}, proto.PurposeRoom{Purpose: proto.PurposeMailOut, ID: ids.MailOut}) {
			if room.ID == "" || room.ID == c.own {
				continue
			}
			if _, err := client.Join(t.Context(), room.ID); err == nil {
				t.Errorf("%s joined the %s room", c.name, room.Purpose)
			}
			txn, err := matrix.NewTxnID()
			if err != nil {
				t.Fatal(err)
			}
			body, err := json.Marshal(map[string]string{"msgtype": "m.text", "body": "x"})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := client.Send(t.Context(), room.ID, proto.MessageType, txn, body); err == nil {
				t.Errorf("%s posted in the %s room", c.name, room.Purpose)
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
