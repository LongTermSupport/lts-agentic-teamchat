package wiring

import (
	"encoding/json"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// A human's image is delivered as an entry, not dropped: the member receives a record for the
// event that says it is media and gives its declared type, size and file name. The bytes are
// never part of it.
func TestE2EAHumansImageIsDelivered(t *testing.T) {
	w := newWorld(t, fakeServer(t))
	s := w.seated()
	content := humanTo("m.image", "photo.png", w.user(me))
	content["url"] = "mxc://" + w.team.server + "/abc"
	content["info"] = map[string]any{"mimetype": "image/png", "size": 1234}
	data, err := json.Marshal(content)
	check(t, err)
	id, err := w.client(alice).Send(t.Context(), w.main, proto.MessageType, "", data)
	check(t, err)
	var got map[string]any
	for _, r := range s.recvUntil(id) {
		if r["id"] == id {
			got = r
		}
	}
	const want = "media: image; type: image/png; size: 1234 bytes; file: photo.png"
	if got["text"] != want {
		t.Fatalf("the image's record = %v, want its text %q", got, want)
	}
	if n := countOf(w.bounces(), id); n != 0 {
		t.Errorf("a delivered image was bounced %d times: %s", n, describeReceipts(w.bounces()))
	}
}
