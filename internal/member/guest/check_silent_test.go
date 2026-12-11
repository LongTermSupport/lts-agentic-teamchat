package guest

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/exits"
)

// silentServer is a homeserver that takes the connection and never answers: a machine that is
// down and drops packets looks so. It gives the host:port it listens on.
func silentServer(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var held []net.Conn
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			mu.Lock()
			held = append(held, c)
			mu.Unlock()
		}
	}()
	t.Cleanup(func() {
		if err := ln.Close(); err != nil {
			t.Error(err)
		}
		mu.Lock()
		defer mu.Unlock()
		for _, c := range held {
			if err := c.Close(); err != nil {
				t.Error(err)
			}
		}
	})
	return ln.Addr().String()
}

// A server that accepts and never answers is a server that does not answer: the check's own
// deadline is the no-answer, so the seat starts disconnected and the host is in the notice.
func TestCheckPassesWhileTheHomeserverNeverAnswers(t *testing.T) {
	addr := silentServer(t)
	w := newGuestWorld(t)
	c := w.checker()
	c.ReachTimeout = 200 * time.Millisecond
	stdin := stdinWith(t, "http://"+addr, "")
	start := time.Now()
	if err := c.Check(t.Context(), agentUser(t), alpha(t), Input{Stdin: strings.NewReader(stdin)}); err != nil {
		t.Fatalf("a homeserver that never answers failed the check: %v", err)
	}
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("the check took %v, want its own short bound", took)
	}
	got := w.notice.String()
	if !strings.Contains(got, addr) || !strings.Contains(got, "disconnected") || !strings.HasSuffix(got, "\n") {
		t.Errorf("notice %q: want one line naming %s and disconnected", got, addr)
	}
}

// A caller that cancels is not a homeserver that did not answer.
func TestCheckFailsWhenTheCallerEndsTheCheck(t *testing.T) {
	addr := silentServer(t)
	w := newGuestWorld(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	err := w.checker().Check(ctx, agentUser(t), alpha(t), Input{Stdin: strings.NewReader(stdinWith(t, "http://"+addr, ""))})
	if err == nil {
		t.Fatal("a cancelled check passed")
	}
	if w.notice.Len() != 0 {
		t.Errorf("notice %q, want none", w.notice.String())
	}
}

// An answer that is not the endpoint's is a failure, however it came: it is not a server that
// was silent.
func TestCheckStillFailsAMalformedAnswer(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) {
		if _, err := rw.Write([]byte("not json")); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(srv.Close)
	w := newGuestWorld(t)
	wantCode(t, w.check(t, stdinWith(t, srv.URL, "")), 78, exits.CodeReach)
	if w.notice.Len() != 0 {
		t.Errorf("notice %q, want none", w.notice.String())
	}
}

// The notice names the host the check tried and never the credentials the URL may carry.
func TestNoticeHostHidesCredentials(t *testing.T) {
	for in, want := range map[string]string{
		"https://bus.example.com:8448":      "bus.example.com:8448",
		"http://user:pw@127.0.0.1:1":        "127.0.0.1:1",
		"http://127.0.0.1:1":                "127.0.0.1:1",
		"::not a url::":                     "(unreadable URL)",
		"https://bus.example.com/p?token=1": "bus.example.com",
	} {
		if got := noticeHost(in); got != want {
			t.Errorf("noticeHost(%q) = %q, want %q", in, got, want)
		}
	}
}
