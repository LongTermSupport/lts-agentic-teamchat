package fakehs

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"
)

const (
	uploadPath   = "/_matrix/media/v3/upload"
	downloadBase = "/_matrix/client/v1/media/download/"
)

// upload posts data to the media repository as uid and gives the mxc URI it answers with.
func (tm *team) upload(uid string, data []byte) string {
	tm.t.Helper()
	status, body := tm.s.Handle(context.Background(), http.MethodPost, uploadPath, nil, data, tm.tok[uid])
	if status != http.StatusOK {
		tm.t.Fatalf("upload: %d %s", status, body)
	}
	var got struct {
		ContentURI string `json:"content_uri"`
	}
	if err := json.Unmarshal(body, &got); err != nil {
		tm.t.Fatalf("upload answer %s: %v", body, err)
	}
	return got.ContentURI
}

// download gets the media at the mxc URI as uid.
func (tm *team) download(uid, mxc string) (int, []byte) {
	tm.t.Helper()
	rest, ok := strings.CutPrefix(mxc, "mxc://")
	if !ok {
		tm.t.Fatalf("%q is no mxc URI", mxc)
	}
	return tm.s.Handle(context.Background(), http.MethodGet, downloadBase+rest, nil, nil, tm.tok[uid])
}

func TestUploadedMediaIsDownloaded(t *testing.T) {
	tm := newTeam(t)
	data := []byte("\x00\xff binary \r\n not json")
	uri := tm.upload(tm.human, data)
	if !strings.HasPrefix(uri, "mxc://"+teamServerName+"/") || strings.Count(uri, "/") != 3 {
		t.Fatalf("content_uri %q", uri)
	}
	status, got := tm.download(tm.agent, uri)
	if status != http.StatusOK || string(got) != string(data) {
		t.Errorf("download: %d %q", status, got)
	}
	if again := tm.upload(tm.human, data); again == uri {
		t.Error("two uploads were given one media id")
	}
}

func TestStoredMediaIsDownloaded(t *testing.T) {
	tm := newTeam(t)
	uri := tm.s.StoreMedia([]byte("stored"))
	if status, got := tm.download(tm.human, uri); status != http.StatusOK || string(got) != "stored" {
		t.Errorf("download: %d %q", status, got)
	}
}

func TestMediaNeedsAToken(t *testing.T) {
	tm := newTeam(t)
	uri := tm.s.StoreMedia([]byte("x"))
	status, body := tm.s.Handle(context.Background(), http.MethodPost, uploadPath, nil, []byte("x"), "")
	if status != http.StatusUnauthorized || !strings.Contains(string(body), "M_MISSING_TOKEN") {
		t.Errorf("an upload with no token: %d %s", status, body)
	}
	rest := strings.TrimPrefix(uri, "mxc://")
	status, body = tm.s.Handle(context.Background(), http.MethodGet, downloadBase+rest, nil, nil, "")
	if status != http.StatusUnauthorized || !strings.Contains(string(body), "M_MISSING_TOKEN") {
		t.Errorf("a download with no token: %d %s", status, body)
	}
	status, body = tm.s.Handle(context.Background(), http.MethodGet, downloadBase+rest, nil, nil, "not-a-token")
	if status != http.StatusUnauthorized || !strings.Contains(string(body), "M_UNKNOWN_TOKEN") {
		t.Errorf("a download with an unknown token: %d %s", status, body)
	}
}

func TestMissingMediaIsNotFound(t *testing.T) {
	tm := newTeam(t)
	uri := tm.s.StoreMedia([]byte("x"))
	id := uri[strings.LastIndex(uri, "/")+1:]
	for _, rest := range []string{teamServerName + "/nosuchmedia", "other.example/" + id} {
		status, body := tm.s.Handle(context.Background(), http.MethodGet, downloadBase+rest, nil, nil, tm.tok[tm.human])
		if status != http.StatusNotFound || !strings.Contains(string(body), "M_NOT_FOUND") {
			t.Errorf("%s: %d %s", rest, status, body)
		}
	}
}

func TestAnUploadOverTheRequestLimitIsRefused(t *testing.T) {
	tm := newTeam(t)
	big := make([]byte, tuwunelMaxRequestBytes+1)
	status, body := tm.s.Handle(context.Background(), http.MethodPost, uploadPath, nil, big, tm.tok[tm.human])
	if status != http.StatusRequestEntityTooLarge || !strings.Contains(string(body), "M_TOO_LARGE") {
		t.Errorf("an upload of %d bytes: %d %s", len(big), status, body)
	}
}

// Over HTTP the download is the bytes as they are, with their Content-Length and a type that is
// not JSON.
func TestMediaOverHTTP(t *testing.T) {
	w := serve(t)
	data := "\x00\x01\x02 not json \xff"
	up := w.must(http.MethodPost, uploadPath, w.tm.tok[w.tm.human], data)
	var got struct {
		ContentURI string `json:"content_uri"`
	}
	if up.status != http.StatusOK {
		t.Fatalf("upload: %d %s", up.status, up.body)
	}
	if err := json.Unmarshal([]byte(up.body), &got); err != nil {
		t.Fatal(err)
	}
	down := w.must(http.MethodGet, downloadBase+strings.TrimPrefix(got.ContentURI, "mxc://"), w.tm.tok[w.tm.agent], "")
	if down.status != http.StatusOK || down.body != data {
		t.Errorf("download: %d %q", down.status, down.body)
	}
	if down.header.Get("Content-Length") != strconv.Itoa(len(data)) || down.header.Get("Content-Type") != "application/octet-stream" {
		t.Errorf("headers %v", down.header)
	}
}
