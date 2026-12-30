package teamsync

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/exits"
	"github.com/LongTermSupport/lts-agentic-teamchat/matrix"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// mediaContent is a human's media message of msgtype, its file at url and its declared info.
func mediaContent(msgtype, body, url string, info map[string]any) map[string]any {
	c := map[string]any{"msgtype": msgtype, "body": body, "url": url}
	if info != nil {
		c["info"] = info
	}
	return c
}

func sumOf(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// namesIn are the names in dir.
func namesIn(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	check(t, err)
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

// Media is fetched through the member's own token to a file in its own directory, named from the
// bytes' SHA-256 and a fixed extension for the declared type, never from what the sender wrote.
func TestMediaIsFetchedToTheMembersOwnDirectory(t *testing.T) {
	w := newWorld(t)
	tm := w.newTeam()
	data := append([]byte("\x89PNG\r\n\x1a\n"), "not really a picture"...)
	info := map[string]any{"mimetype": "image/png", "size": len(data)}
	id := w.say(alice, mediaContent("m.image", "../../etc/passwd.sh", w.srv.StoreMedia(data), info))
	got, err := tm.Media(t.Context(), id, nil, nil)
	check(t, err)
	dir := w.seat.Dir() + "/media"
	if got.Path != dir+"/"+sumOf(data)+".png" || got.SHA256 != sumOf(data) || got.Size != int64(len(data)) ||
		got.ID != id || got.Team != w.team || got.Mime == nil || *got.Mime != "image/png" {
		t.Errorf("media = %+v", got)
	}
	onDisk, err := os.ReadFile(got.Path)
	check(t, err)
	if string(onDisk) != string(data) {
		t.Errorf("the file holds %q", onDisk)
	}
	for path, want := range map[string]os.FileMode{got.Path: 0o600, dir: 0o700} {
		st, err := os.Stat(path)
		check(t, err)
		if st.Mode().Perm() != want {
			t.Errorf("%s has mode %v, want %v", path, st.Mode().Perm(), want)
		}
	}
	if names := namesIn(t, dir); len(names) != 1 || names[0] != filepath.Base(got.Path) {
		t.Errorf("the media directory holds %v", names)
	}
	again, err := tm.Media(t.Context(), id, nil, nil)
	if err != nil || again.Path != got.Path {
		t.Errorf("a second fetch: %+v %v", again, err)
	}
}

func TestMediaWithNoDeclaredTypeOrSize(t *testing.T) {
	w := newWorld(t)
	tm := w.newTeam()
	data := []byte("x")
	id := w.say(alice, mediaContent("m.file", "notes.txt", w.srv.StoreMedia(data), map[string]any{"mimetype": "not a type", "size": "big"}))
	got, err := tm.Media(t.Context(), id, nil, nil)
	check(t, err)
	if got.Mime != nil || got.Size != 1 || got.Path != w.seat.Dir()+"/media/"+sumOf(data) {
		t.Errorf("media = %+v", got)
	}
}

// The first bytes of each image type media accepts.
var (
	pngBytes  = append([]byte("\x89PNG\r\n\x1a\n"), "png body"...)
	jpegBytes = append([]byte("\xff\xd8\xff\xe0\x00\x10JFIF\x00"), "jpeg body"...)
	gifBytes  = append([]byte("GIF89a"), "gif body"...)
	webpBytes = append([]byte("RIFF\x20\x00\x00\x00WEBPVP8 "), "webp body"...)
)

// Issue 151: an image's type and its file's extension come from its bytes (png, jpeg, webp, gif),
// never from the declared type or the file name: the declared type is the sender's word.
func TestMediaOfAnImageIsTypedByItsBytes(t *testing.T) {
	for name, tc := range map[string]struct {
		msgtype string
		info    map[string]any
		data    []byte
		ext     string
		mime    string
	}{
		"declared png, a gif":     {"m.image", map[string]any{"mimetype": "image/png"}, gifBytes, ".gif", "image/gif"},
		"no declared type":        {"m.image", nil, jpegBytes, ".jpg", "image/jpeg"},
		"a wrong declared type":   {"m.image", map[string]any{"mimetype": "text/plain"}, pngBytes, ".png", "image/png"},
		"an image sent as file":   {"m.file", map[string]any{"mimetype": "image/webp"}, webpBytes, ".webp", "image/webp"},
		"a file that is an image": {"m.file", nil, pngBytes, ".png", "image/png"},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			tm := w.newTeam()
			id := w.say(alice, mediaContent(tc.msgtype, "whatever.sh", w.srv.StoreMedia(tc.data), tc.info))
			got, err := tm.Media(t.Context(), id, nil, nil)
			check(t, err)
			if want := w.seat.Dir() + "/media/" + sumOf(tc.data) + tc.ext; got.Path != want {
				t.Errorf("path %q, want %q", got.Path, want)
			}
			if got.Mime == nil || *got.Mime != tc.mime {
				t.Errorf("type %v, want %q", got.Mime, tc.mime)
			}
		})
	}
}

// Issue 151: a message that says it is an image, by its type or by its declared mimetype, and whose
// bytes are not a png, jpeg, webp or gif is refused by name, and nothing is kept: a vector image,
// a page, a script and an executable are never written as an image.
func TestMediaDeclaredAnImageButNotOneIsRefusedAndNothingIsKept(t *testing.T) {
	for name, tc := range map[string]struct {
		msgtype string
		info    map[string]any
		data    []byte
	}{
		"text as an image":          {"m.image", nil, []byte("just words")},
		"a vector image":            {"m.image", map[string]any{"mimetype": "image/svg+xml"}, []byte("<svg xmlns='http://www.w3.org/2000/svg'><script>x</script></svg>")},
		"a page declared png":       {"m.file", map[string]any{"mimetype": "image/png"}, []byte("<!DOCTYPE html><html></html>")},
		"an executable as an image": {"m.image", map[string]any{"mimetype": "image/jpeg"}, []byte("\x7fELF\x02\x01\x01\x00")},
		"an empty image":            {"m.image", nil, []byte{}},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			tm := w.newTeam()
			id := w.say(alice, mediaContent(tc.msgtype, "a.png", w.srv.StoreMedia(tc.data), tc.info))
			_, err := tm.Media(t.Context(), id, nil, nil)
			if !isCode(err, exits.CodeSchema) || !strings.Contains(err.Error(), "png, jpeg, webp or gif") {
				t.Errorf("not an image: %v, want a refusal naming the allowed types", err)
			}
			if names := namesIn(t, w.seat.Dir()+"/media"); len(names) != 0 {
				t.Errorf("the media directory holds %v", names)
			}
		})
	}
}

// Issue 151: the member's own media directory holds a file only for mediaLife; the next fetch into
// it removes what is older, and a stale partial download with it, and keeps what is newer.
func TestMediaFilesPastTheirLifeAreRemovedOnTheNextFetch(t *testing.T) {
	w := newWorld(t)
	tm := w.newTeam()
	fetch := func(data []byte) string {
		t.Helper()
		id := w.say(alice, mediaContent("m.image", "a.png", w.srv.StoreMedia(data), nil))
		got, err := tm.Media(t.Context(), id, nil, nil)
		check(t, err)
		return got.Path
	}
	old, recent := fetch(append(pngBytes, "old"...)), fetch(append(pngBytes, "recent"...))
	stale := filepath.Join(filepath.Dir(old), ".media-1234.part")
	check(t, os.WriteFile(stale, []byte("half"), 0o600))
	now := time.UnixMilli(w.clk.WallMS())
	for path, age := range map[string]time.Duration{old: mediaLife + time.Hour, stale: mediaLife + time.Hour, recent: mediaLife - time.Hour} {
		check(t, os.Chtimes(path, now.Add(-age), now.Add(-age)))
	}
	fresh := fetch(append(pngBytes, "fresh"...))
	for path, want := range map[string]bool{old: false, stale: false, recent: true, fresh: true} {
		if _, err := os.Stat(path); (err == nil) != want {
			t.Errorf("%s: present = %v, want %v (%v)", filepath.Base(path), err == nil, want, err)
		}
	}
}

// A file past its life that its own post is fetched again for is fetched again, not lost.
func TestMediaPastItsLifeIsFetchedAgainWhenAsked(t *testing.T) {
	w := newWorld(t)
	tm := w.newTeam()
	data := slices.Concat(pngBytes, []byte("again"))
	id := w.say(alice, mediaContent("m.image", "a.png", w.srv.StoreMedia(data), nil))
	first, err := tm.Media(t.Context(), id, nil, nil)
	check(t, err)
	now := time.UnixMilli(w.clk.WallMS())
	check(t, os.Chtimes(first.Path, now.Add(-mediaLife-time.Hour), now.Add(-mediaLife-time.Hour)))
	again, err := tm.Media(t.Context(), id, nil, nil)
	check(t, err)
	if again.Path != first.Path {
		t.Fatalf("path %q, want %q", again.Path, first.Path)
	}
	onDisk, err := os.ReadFile(again.Path)
	check(t, err)
	if string(onDisk) != string(data) {
		t.Errorf("the file holds %q", onDisk)
	}
}

func TestMediaToAnOutPath(t *testing.T) {
	w := newWorld(t)
	tm := w.newTeam()
	data := []byte("some audio")
	id := w.say(alice, mediaContent("m.audio", "a.ogg", w.srv.StoreMedia(data), map[string]any{"size": len(data)}))
	out := filepath.Join(t.TempDir(), "voice.bin")
	got, err := tm.Media(t.Context(), id, new(proto.PurposeMain), &out)
	check(t, err)
	if got.Path != out || got.SHA256 != sumOf(data) || got.Mime != nil {
		t.Errorf("media = %+v", got)
	}
	onDisk, err := os.ReadFile(out)
	check(t, err)
	st, err := os.Stat(out)
	check(t, err)
	if string(onDisk) != string(data) || st.Mode().Perm() != 0o600 {
		t.Errorf("the file holds %q with mode %v", onDisk, st.Mode().Perm())
	}
	if names := namesIn(t, filepath.Dir(out)); len(names) != 1 {
		t.Errorf("the directory holds %v, want the file alone", names)
	}
	if _, err := tm.Media(t.Context(), id, nil, &out); !isCode(err, exits.CodeUsage) {
		t.Errorf("an --out that exists: %v", err)
	}
	if string(onDisk) != string(data) {
		t.Error("the file was overwritten")
	}
	rel := "voice.bin"
	if _, err := tm.Media(t.Context(), id, nil, &rel); !isCode(err, exits.CodeUsage) {
		t.Errorf("a relative --out: %v", err)
	}
	missing := filepath.Join(t.TempDir(), "no", "such", "dir", "x.bin")
	if _, err := tm.Media(t.Context(), id, nil, &missing); !isCode(err, exits.CodeUsage) {
		t.Errorf("an --out in a directory that does not exist: %v", err)
	}
}

func TestMediaRefusesWhatIsNotAHumansMedia(t *testing.T) {
	w := newWorld(t)
	tm := w.newTeam()
	text := w.say(alice, human("just words"))
	if _, err := tm.Media(t.Context(), text, nil, nil); !isCode(err, exits.CodeSchema) {
		t.Errorf("a text: %v", err)
	}
	peerText := w.agentText(peer, "to coord", user(coord))
	if _, err := tm.Media(t.Context(), peerText, nil, nil); !isCode(err, exits.CodeSchema) {
		t.Errorf("an agent's text: %v", err)
	}
	emote := w.say(alice, map[string]any{"msgtype": "m.emote", "body": "waves"})
	if _, err := tm.Media(t.Context(), emote, nil, nil); !isCode(err, exits.CodeUntrusted) {
		t.Errorf("an emote: %v", err)
	}
	if _, err := tm.Media(t.Context(), "$"+"nosucheventanywhere_aaaaaaaaaaaaaaaaaaaaaa", nil, nil); !isCode(err, exits.CodeNotFound) {
		t.Errorf("a missing event: %v", err)
	}
	if _, err := os.Stat(w.seat.Dir() + "/media"); !os.IsNotExist(err) {
		t.Errorf("a refused event made the media directory: %v", err)
	}
}

func TestMediaRefusesEncryptedMedia(t *testing.T) {
	w := newWorld(t)
	tm := w.newTeam()
	content := map[string]any{
		"msgtype": "m.image", "body": "secret.png",
		"file": map[string]any{"url": w.srv.StoreMedia([]byte("ciphertext")), "v": "v2", "key": map[string]any{"k": "x"}},
	}
	id := w.say(alice, content)
	_, err := tm.Media(t.Context(), id, nil, nil)
	if !isCode(err, exits.CodeSchema) || !strings.Contains(err.Error(), "unsupported") {
		t.Errorf("encrypted media: %v, want a refusal that says unsupported", err)
	}
}

func TestMediaRefusesAURLThatIsNotAnMXC(t *testing.T) {
	w := newWorld(t)
	tm := w.newTeam()
	for _, url := range []string{
		"", "https://" + server + "/abc", "mxc://", "mxc://" + server, "mxc://" + server + "/", "mxc://" + server + "/a/b",
		"mxc://" + server + "/..", "mxc://../abc", "mxc://" + server + "/a?b=c",
	} {
		id := w.say(alice, mediaContent("m.image", "a.png", url, nil))
		if _, err := tm.Media(t.Context(), id, nil, nil); !isCode(err, exits.CodeSchema) {
			t.Errorf("url %q: %v", url, err)
		}
	}
	noURL := w.say(alice, map[string]any{"msgtype": "m.image", "body": "a.png"})
	if _, err := tm.Media(t.Context(), noURL, nil, nil); !isCode(err, exits.CodeSchema) {
		t.Errorf("no url: %v", err)
	}
	if _, err := os.Stat(w.seat.Dir() + "/media"); !os.IsNotExist(err) {
		t.Errorf("a refused url made the media directory: %v", err)
	}
}

// The limit holds whatever the event declared, and nothing is left behind when it is refused.
func TestMediaOverTheLimitIsRefusedAndNothingIsKept(t *testing.T) {
	w := newWorld(t)
	tm := w.newTeam()
	big := make([]byte, matrix.MaxMediaBytes+1)
	id := w.say(alice, mediaContent("m.video", "film.mp4", w.srv.StoreMedia(big), map[string]any{"size": 10}))
	if _, err := tm.Media(t.Context(), id, nil, nil); !isCode(err, exits.CodeSize) {
		t.Errorf("a file over the limit: %v", err)
	}
	out := filepath.Join(t.TempDir(), "film.mp4")
	if _, err := tm.Media(t.Context(), id, nil, &out); !isCode(err, exits.CodeSize) {
		t.Errorf("a file over the limit, to a path: %v", err)
	}
	if names := namesIn(t, filepath.Dir(out)); len(names) != 0 {
		t.Errorf("the --out directory holds %v", names)
	}
	if names := namesIn(t, w.seat.Dir()+"/media"); len(names) != 0 {
		t.Errorf("the media directory holds %v", names)
	}
}

// A declared size over the limit is refused before a byte is asked for: no file or directory is made.
func TestMediaDeclaredOverTheLimitIsRefusedBeforeTheRequest(t *testing.T) {
	w := newWorld(t)
	tm := w.newTeam()
	id := w.say(alice, mediaContent("m.video", "film.mp4", w.srv.StoreMedia([]byte("small")), map[string]any{"size": matrix.MaxMediaBytes + 1}))
	if _, err := tm.Media(t.Context(), id, nil, nil); !isCode(err, exits.CodeSize) {
		t.Errorf("a declared size over the limit: %v", err)
	}
	if _, err := os.Stat(w.seat.Dir() + "/media"); !os.IsNotExist(err) {
		t.Errorf("a refused declaration made the media directory: %v", err)
	}
}

func TestMediaOfADifferentSizeThanDeclaredIsRefusedAndNothingIsKept(t *testing.T) {
	w := newWorld(t)
	tm := w.newTeam()
	id := w.say(alice, mediaContent("m.file", "a.bin", w.srv.StoreMedia([]byte("12345")), map[string]any{"size": 3}))
	if _, err := tm.Media(t.Context(), id, nil, nil); !isCode(err, exits.CodeSchema) {
		t.Errorf("a file of another size: %v", err)
	}
	if names := namesIn(t, w.seat.Dir()+"/media"); len(names) != 0 {
		t.Errorf("the media directory holds %v", names)
	}
}

func TestMediaMissingFromTheServerIsNotFound(t *testing.T) {
	w := newWorld(t)
	tm := w.newTeam()
	id := w.say(alice, mediaContent("m.image", "gone.png", "mxc://"+server+"/nosuchmedia", nil))
	if _, err := tm.Media(t.Context(), id, nil, nil); !isCode(err, exits.CodeNotFound) {
		t.Errorf("media the server does not hold: %v", err)
	}
	if names := namesIn(t, w.seat.Dir()+"/media"); len(names) != 0 {
		t.Errorf("the media directory holds %v", names)
	}
}
