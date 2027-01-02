package fakehs

import (
	"net/http"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/testwait"
)

// A test that waits for a request the code under test makes needs the server to say so when it
// arrives, not to be read in a loop of yields (issue 201): OnRequest is called with each request
// the server records, after it is recorded and outside the server's lock.
func TestOnRequestIsCalledWithEachRecordedRequest(t *testing.T) {
	seen := make(chan Request, 4)
	s := New(Options{ServerName: "hs.test", OnRequest: func(r Request) { seen <- r }})
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	})
	client := &http.Client{Transport: &http.Transport{Proxy: nil, DisableKeepAlives: true}}
	resp, err := client.Get(s.URL() + "/_matrix/client/versions")
	if err != nil {
		t.Fatal(err)
	}
	if err := resp.Body.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case r := <-seen:
		if r.Method != http.MethodGet || r.Path != "/_matrix/client/versions" {
			t.Fatalf("the callback got %+v", r)
		}
		if got := s.Requests(); len(got) != 1 {
			t.Fatalf("the request was not recorded before the callback: %+v", got)
		}
	case <-time.After(testwait.Budget):
		t.Fatal("OnRequest was never called")
	}
}
