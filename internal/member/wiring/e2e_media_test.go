package wiring

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/matrix"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// postMedia is alice's media message of msgtype to main, mentioning me: its file at url and its
// declared info, when it has one.
func (w *world) postMedia(msgtype, body, url string, info map[string]any) string {
	w.t.Helper()
	content := humanTo(msgtype, body, w.user(me))
	content["url"] = url
	if info != nil {
		content["info"] = info
	}
	data, err := json.Marshal(content)
	check(w.t, err)
	id, err := w.client(alice).Send(w.t.Context(), w.main, proto.MessageType, "", data)
	check(w.t, err)
	return id
}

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

// `teamchat media <id>` of a delivered image downloads its file through the member's own token
// into the member's media directory and prints the file's path, SHA-256 and size; to an --out
// path it never overwrites.
func TestE2EMediaFetchesAnImageThroughTheMembersCredentials(t *testing.T) {
	w := newWorld(t, fakeServer(t))
	s := w.seated()
	data := []byte("\x89PNG\r\n\x1a\n not a real picture, only bytes")
	sum := sha256.Sum256(data)
	hexSum := hex.EncodeToString(sum[:])
	id := w.postMedia("m.image", "../../photo.png", w.hs.fake.StoreMedia(data), map[string]any{"mimetype": "image/png", "size": len(data)})
	s.recvUntil(id)

	recs := s.records("media", id, "--team", w.team.name)
	if len(recs) != 1 || recs[0]["kind"] != "media" {
		t.Fatalf("media printed %v", recs)
	}
	got := recs[0]
	wantPath := w.state + "/" + teamName + "/media/" + hexSum + ".png"
	if got["path"] != wantPath || got["sha256"] != hexSum || got["size"] != float64(len(data)) || got["id"] != id || got["mime"] != "image/png" {
		t.Fatalf("the media record = %v, want path %s", got, wantPath)
	}
	onDisk, err := os.ReadFile(wantPath)
	check(t, err)
	if string(onDisk) != string(data) {
		t.Errorf("the file holds %q", onDisk)
	}

	out := filepath.Join(t.TempDir(), "photo.png")
	recs = s.records("media", id, "--team", w.team.name, "--out", out)
	if len(recs) != 1 || recs[0]["path"] != out || recs[0]["sha256"] != hexSum {
		t.Fatalf("media --out printed %v", recs)
	}
	onDisk, err = os.ReadFile(out)
	check(t, err)
	if string(onDisk) != string(data) {
		t.Errorf("the --out file holds %q", onDisk)
	}
	if r := s.exec("media", id, "--team", w.team.name, "--out", out); r.ExitCode != 64 || !strings.Contains(string(r.Stderr), `"code":"usage"`) {
		t.Errorf("media --out of a file that exists: exit %d, stderr %s", r.ExitCode, r.Stderr)
	}
}

// What media refuses is refused by name, with the exit that class has, and leaves no file.
func TestE2EMediaRefusesWhatItCannotFetch(t *testing.T) {
	w := newWorld(t, fakeServer(t))
	s := w.seated()
	over := w.postMedia("m.video", "film.mp4", w.hs.fake.StoreMedia(make([]byte, matrix.MaxMediaBytes+1)), map[string]any{"size": 10})
	gone := w.postMedia("m.image", "gone.png", "mxc://"+w.team.server+"/nosuchmedia", nil)
	badURL := w.postMedia("m.file", "a.bin", "https://"+w.team.server+"/a.bin", nil)
	encrypted, err := json.Marshal(map[string]any{
		"msgtype": "m.image", "body": "secret.png", "m.mentions": map[string]any{"user_ids": []string{w.user(me)}},
		"file": map[string]any{"url": w.hs.fake.StoreMedia([]byte("ciphertext")), "v": "v2"},
	})
	check(t, err)
	enc, err := w.client(alice).Send(t.Context(), w.main, proto.MessageType, "", encrypted)
	check(t, err)
	text := w.say("just words")
	out := filepath.Join(t.TempDir(), "x.bin")
	for _, c := range []struct {
		name, id string
		exit     int
		code     string
	}{
		{"over the limit", over, 10, "size"},
		{"missing on the server", gone, 23, "not-found"},
		{"a url that is not an mxc", badURL, 10, "schema"},
		{"encrypted", enc, 10, "schema"},
		{"a text", text, 10, "schema"},
	} {
		r := s.exec("media", c.id, "--team", w.team.name, "--out", out)
		if r.ExitCode != c.exit || !strings.Contains(string(r.Stderr), `"code":"`+c.code+`"`) {
			t.Errorf("%s: exit %d, stdout %s, stderr %s; want exit %d and code %s", c.name, r.ExitCode, r.Stdout, r.Stderr, c.exit, c.code)
		}
	}
	if r := s.exec("media", enc, "--team", w.team.name); !strings.Contains(string(r.Stderr), "unsupported") {
		t.Errorf("encrypted media is not refused as unsupported: %s", r.Stderr)
	}
	if names, err := os.ReadDir(filepath.Dir(out)); err != nil || len(names) != 0 {
		t.Errorf("the --out directory holds %v (%v), want nothing", names, err)
	}
	if names, err := os.ReadDir(w.state + "/" + teamName + "/media"); err == nil && len(names) != 0 {
		t.Errorf("the media directory holds %v, want nothing", names)
	}
}
