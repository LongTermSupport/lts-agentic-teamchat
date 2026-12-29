package fakehs

import (
	"context"
	"net/http"
	"testing"
)

const versionsPath = "/_matrix/client/versions"

// startedServer is a server serving over HTTP, closed with the test, and a client that keeps no
// connection between requests.
func startedServer(t *testing.T) (*Server, *http.Client) {
	t.Helper()
	s := New(Options{ServerName: "hs.test"})
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	})
	return s, &http.Client{Transport: &http.Transport{Proxy: nil, DisableKeepAlives: true}}
}

// get asks for versionsPath under ctx and sends the error of the exchange, nil when it was
// answered, to done.
func get(ctx context.Context, s *Server, c *http.Client, done chan<- error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.URL()+versionsPath, nil)
	if err != nil {
		done <- err
		return
	}
	resp, err := c.Do(req)
	if err != nil {
		done <- err
		return
	}
	done <- resp.Body.Close()
}

// A request held at a gate has been received and not answered: it is in flight, and it is no
// longer once the server has answered it. The server is stopped before the second look, which
// waits for the handlers to end, so the look is not a race against the answer.
func TestARequestHeldAtAGateIsInFlightUntilItIsAnswered(t *testing.T) {
	s, c := startedServer(t)
	g := s.Gate(http.MethodGet, versionsPath)
	done := make(chan error, 1)
	go get(t.Context(), s, c, done)
	if err := g.Held(t.Context()); err != nil {
		t.Fatal(err)
	}
	got := s.InFlight()
	if len(got) != 1 || got[0].Method != http.MethodGet || got[0].Path != versionsPath {
		t.Fatalf("in flight while held: %+v, want the one GET of %s", got, versionsPath)
	}
	g.Pass()
	if err := <-done; err != nil {
		t.Fatalf("the request let go was not answered: %v", err)
	}
	if err := s.Stop(); err != nil {
		t.Fatal(err)
	}
	if got := s.InFlight(); len(got) != 0 {
		t.Fatalf("in flight after the answer: %+v, want none", got)
	}
}

// A server that has received nothing has nothing in flight, and a request answered at once is not
// in flight after it.
func TestARequestAnsweredAtOnceIsNeverLeftInFlight(t *testing.T) {
	s, c := startedServer(t)
	if got := s.InFlight(); len(got) != 0 {
		t.Fatalf("in flight before any request: %+v", got)
	}
	done := make(chan error, 1)
	go get(t.Context(), s, c, done)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if err := s.Stop(); err != nil {
		t.Fatal(err)
	}
	if got := s.InFlight(); len(got) != 0 {
		t.Fatalf("in flight after an answered request: %+v", got)
	}
	if got := s.Requests(); len(got) != 1 {
		t.Fatalf("requests received: %+v, want the one", got)
	}
}

// A held request whose caller goes is not answered, and it is not in flight after its handler
// has ended.
func TestAHeldRequestWhoseCallerWentIsNotLeftInFlight(t *testing.T) {
	s, c := startedServer(t)
	g := s.Gate(http.MethodGet, versionsPath)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go get(ctx, s, c, done)
	if err := g.Held(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := s.InFlight(); len(got) != 1 {
		t.Fatalf("in flight while held: %+v, want one", got)
	}
	cancel()
	if err := <-done; err == nil {
		t.Fatal("a request whose caller went was answered")
	}
	if err := s.Stop(); err != nil {
		t.Fatal(err)
	}
	if got := s.InFlight(); len(got) != 0 {
		t.Fatalf("in flight after the caller went: %+v, want none", got)
	}
}
