package fakehs

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
)

const (
	mediaUploadPath = "/_matrix/media/v3/upload"
	mediaOctets     = "application/octet-stream"
)

var mediaDownloadRE = regexp.MustCompile(`^/_matrix/client/v1/media/download/([^/]+)/([^/]+)$`)

// StoreMedia keeps data as an upload does and gives its mxc URI, for a test whose file the upload
// route would refuse (over the request limit). The media is held in memory; a Snapshot does not
// carry it.
func (s *Server) StoreMedia(data []byte) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.keepMedia(data)
}

func (s *Server) keepMedia(data []byte) string {
	id := hex.EncodeToString(randomBytes(12))
	s.media[id] = append([]byte(nil), data...)
	return "mxc://" + s.name + "/" + id
}

// mediaAnswer answers the media routes, whose bodies are not JSON: an upload of any bytes, and
// the authenticated download. The request is not one of them when the second result is false.
func (s *Server) mediaAnswer(method, path string, body []byte, token string) (outcome, bool) {
	download := mediaDownloadRE.FindStringSubmatch(path)
	switch {
	case method == http.MethodPost && path == mediaUploadPath:
		return s.mediaOutcome(token, func() (outcome, error) { return s.upload(body) }), true
	case method == http.MethodGet && download != nil:
		server, id := unquote(download[1]), unquote(download[2])
		return s.mediaOutcome(token, func() (outcome, error) { return s.fetch(server, id) }), true
	}
	return outcome{}, false
}

// mediaOutcome is act's outcome for a signed-in user, or the answer that refuses the request.
func (s *Server) mediaOutcome(token string, act func() (outcome, error)) outcome {
	if err := s.authenticate(&request{}, token, authUser); err != nil {
		return mediaFailure(err)
	}
	out, err := act()
	if err != nil {
		return mediaFailure(err)
	}
	return out
}

func mediaFailure(err error) outcome {
	if api, ok := errors.AsType[*apiError](err); ok {
		return errorOutcome(api)
	}
	return errorOutcome(&apiError{status: http.StatusInternalServerError, errcode: errUnknown, text: "fake: " + err.Error()})
}

func (s *Server) upload(body []byte) (outcome, error) {
	if s.quirks.MaxRequestBytes > 0 && len(body) > s.quirks.MaxRequestBytes {
		return outcome{}, &apiError{status: http.StatusRequestEntityTooLarge, errcode: "M_TOO_LARGE", text: "Request body too large."}
	}
	raw, err := json.Marshal(map[string]string{"content_uri": s.keepMedia(body)})
	if err != nil {
		return outcome{}, err
	}
	return outcome{status: http.StatusOK, body: raw}, nil
}

func (s *Server) fetch(server, id string) (outcome, error) {
	data, ok := s.media[id]
	if server != s.name || !ok {
		return outcome{}, notFound("Media not found.")
	}
	return outcome{status: http.StatusOK, body: data, contentType: mediaOctets}, nil
}
