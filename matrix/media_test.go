package matrix

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/matrix/fakehs"
)

// mediaOf stores data on the fake homeserver and gives the server name and media id of its mxc
// URI.
func mediaOf(t *testing.T, srv *fakehs.Server, data []byte) (string, string) {
	t.Helper()
	server, id, err := ParseMXC(srv.StoreMedia(data))
	if err != nil {
		t.Fatal(err)
	}
	return server, id
}

// chunked is a server that answers any request 200 with body and no Content-Length.
func chunked(t *testing.T, body []byte) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		if _, err := w.Write(body); err != nil {
			return
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

var errDiskFull = errors.New("disk full")

type fullWriter struct{}

func (fullWriter) Write([]byte) (int, error) { return 0, errDiskFull }

func TestParseMXC(t *testing.T) {
	for _, c := range []struct {
		uri, server, id string
	}{
		{"mxc://example.org/abcDEF123", "example.org", "abcDEF123"},
		{"mxc://example.org:8448/a-b_c", "example.org:8448", "a-b_c"},
	} {
		server, id, err := ParseMXC(c.uri)
		if err != nil || server != c.server || id != c.id {
			t.Errorf("%q: %q %q %v", c.uri, server, id, err)
		}
	}
}

func TestParseMXCRefusals(t *testing.T) {
	for _, uri := range []string{
		"", "mxc://", "mxc://example.org", "mxc://example.org/", "mxc:///abc", "mxc://example.org/a/b",
		"https://example.org/abc", "MXC://example.org/abc", "mxc://example.org/..", "mxc://example.org/.",
		"mxc://../abc", "mxc://example.org/a?b", "mxc://example.org/a#b", "mxc://example.org/a%2Fb",
		"mxc://example.org/a\\b", "mxc://example.org/a b\x01", "mxc://example.org/café",
		"mxc://example.org/" + strings.Repeat("a", 256),
	} {
		_, _, err := ParseMXC(uri)
		if !errors.Is(err, ErrInvalid) {
			t.Errorf("%q: %v, want a refusal before a request", uri, err)
		}
	}
}

func TestDownloadMedia(t *testing.T) {
	srv := newServer(t)
	m := user(t, srv, "alice")
	data := []byte("the bytes of a photo")
	server, id := mediaOf(t, srv, data)
	var buf bytes.Buffer
	got, err := m.DownloadMedia(t.Context(), server, id, &buf, MaxMediaBytes, int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	if !bytes.Equal(buf.Bytes(), data) || got.Size != int64(len(data)) || got.SHA256 != hex.EncodeToString(sum[:]) {
		t.Errorf("wrote %q, got %+v", buf.Bytes(), got)
	}
	req := lastRequest(t, srv)
	if req.Method != http.MethodGet || req.Path != "/_matrix/client/v1/media/download/"+server+"/"+id {
		t.Errorf("request %s %s", req.Method, req.Path)
	}
	if !strings.HasPrefix(req.Header.Get("Authorization"), "Bearer ") {
		t.Error("the download did not send the member's token")
	}
}

func TestDownloadMediaOfNoDeclaredSize(t *testing.T) {
	srv := newServer(t)
	m := user(t, srv, "alice")
	server, id := mediaOf(t, srv, []byte{})
	var buf bytes.Buffer
	got, err := m.DownloadMedia(t.Context(), server, id, &buf, MaxMediaBytes, -1)
	if err != nil || got.Size != 0 || buf.Len() != 0 {
		t.Errorf("an empty file: %+v %v", got, err)
	}
}

func TestDownloadMediaMissing(t *testing.T) {
	srv := newServer(t)
	m := user(t, srv, "alice")
	var buf bytes.Buffer
	_, err := m.DownloadMedia(t.Context(), serverName, "nosuchmedia", &buf, MaxMediaBytes, -1)
	wantErr(t, err, ErrNotFound, "")
	if buf.Len() != 0 {
		t.Errorf("wrote %d bytes of a missing file", buf.Len())
	}
}

func TestDownloadMediaTokenRefused(t *testing.T) {
	srv := newServer(t)
	m := newMember(t, srv.URL(), "not-a-token")
	var buf bytes.Buffer
	_, err := m.DownloadMedia(t.Context(), serverName, "abc", &buf, MaxMediaBytes, -1)
	wantErr(t, err, ErrAuthRefused, "")
}

// A declared Content-Length over the limit is refused before a byte is read.
func TestDownloadMediaRefusesADeclaredLengthOverTheLimit(t *testing.T) {
	srv := newServer(t)
	m := user(t, srv, "alice")
	server, id := mediaOf(t, srv, bytes.Repeat([]byte("x"), 100))
	var buf bytes.Buffer
	_, err := m.DownloadMedia(t.Context(), server, id, &buf, 99, -1)
	wantErr(t, err, ErrTooLarge, "")
	if buf.Len() != 0 {
		t.Errorf("wrote %d bytes of a file over the limit", buf.Len())
	}
	buf.Reset()
	if _, err := m.DownloadMedia(t.Context(), server, id, &buf, 100, -1); err != nil || buf.Len() != 100 {
		t.Errorf("a file of exactly the limit: %d bytes, %v", buf.Len(), err)
	}
}

// With no Content-Length the bytes are counted as they come, and the read stops one past the limit.
func TestDownloadMediaStopsAStreamOverTheLimit(t *testing.T) {
	srv := chunked(t, bytes.Repeat([]byte("x"), 1000))
	m := newMember(t, srv.URL, "tok")
	var buf bytes.Buffer
	_, err := m.DownloadMedia(t.Context(), serverName, "abc", &buf, 10, -1)
	wantErr(t, err, ErrTooLarge, "")
	if buf.Len() > 11 {
		t.Errorf("read %d bytes past a limit of 10", buf.Len())
	}
}

func TestDownloadMediaRefusesASizeThatIsNotTheDeclaredOne(t *testing.T) {
	srv := newServer(t)
	m := user(t, srv, "alice")
	server, id := mediaOf(t, srv, []byte("12345"))
	var buf bytes.Buffer
	_, err := m.DownloadMedia(t.Context(), server, id, &buf, MaxMediaBytes, 6)
	wantErr(t, err, ErrSizeMismatch, "")
	if buf.Len() != 0 {
		t.Errorf("a Content-Length that is not the declared size was read: %d bytes", buf.Len())
	}

	stream := chunked(t, []byte("12345"))
	sm := newMember(t, stream.URL, "tok")
	buf.Reset()
	_, err = sm.DownloadMedia(t.Context(), serverName, "abc", &buf, MaxMediaBytes, 4)
	wantErr(t, err, ErrSizeMismatch, "")
	buf.Reset()
	if _, err = sm.DownloadMedia(t.Context(), serverName, "abc", &buf, MaxMediaBytes, 5); err != nil {
		t.Errorf("a stream of the declared size: %v", err)
	}
}

func TestDownloadMediaCutShort(t *testing.T) {
	short := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", "100")
		w.WriteHeader(http.StatusOK)
		if _, err := w.Write([]byte("only a part")); err != nil {
			return
		}
	}))
	defer short.Close()
	m := newMember(t, short.URL, "tok")
	var buf bytes.Buffer
	_, err := m.DownloadMedia(t.Context(), serverName, "abc", &buf, MaxMediaBytes, -1)
	if e := wantErr(t, err, ErrUnreachable, "answer cut short"); !e.Transient() {
		t.Error("a cut download is not transient")
	}
}

func TestDownloadMediaDestinationFailure(t *testing.T) {
	srv := newServer(t)
	m := user(t, srv, "alice")
	server, id := mediaOf(t, srv, []byte("12345"))
	_, err := m.DownloadMedia(t.Context(), server, id, fullWriter{}, MaxMediaBytes, -1)
	if !errors.Is(err, errDiskFull) {
		t.Errorf("a failing destination: %v", err)
	}
}

func TestDownloadMediaSegments(t *testing.T) {
	srv := newServer(t)
	m := user(t, srv, "alice")
	var buf bytes.Buffer
	before := len(srv.Requests())
	for _, c := range [][2]string{{"", "abc"}, {serverName, ""}, {serverName, "a\x01b"}} {
		_, err := m.DownloadMedia(t.Context(), c[0], c[1], &buf, MaxMediaBytes, -1)
		wantErr(t, err, ErrInvalid, detailBadSegment)
	}
	if len(srv.Requests()) != before {
		t.Error("a bad segment reached the server")
	}
}
