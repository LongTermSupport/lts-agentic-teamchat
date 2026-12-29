package teamsync

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/matrix/fakehs"
)

func TestNoRequestInFlightIsSaidSo(t *testing.T) {
	if got := inFlightNamed(nil); !strings.Contains(got, "none in flight") {
		t.Errorf("want it said that none is in flight; got %q", got)
	}
}

func TestTheRequestsInFlightAreNamedOldestFirstWithTheirCount(t *testing.T) {
	got := inFlightNamed([]fakehs.Request{
		{Method: "GET", Path: "/_matrix/client/v3/sync"},
		{Method: "PUT", Path: "/_matrix/client/v3/rooms/r/send/m.room.message/t1"},
	})
	if !strings.Contains(got, "2 in flight") {
		t.Errorf("want the count 2 named; got %q", got)
	}
	first := strings.Index(got, "GET /_matrix/client/v3/sync")
	second := strings.Index(got, "PUT /_matrix/client/v3/rooms/r/send/m.room.message/t1")
	if first < 0 || second < 0 || first > second {
		t.Errorf("want both requests named, the older first; got %q", got)
	}
}

func TestInFlightMeansReceivedAndNotAnswered(t *testing.T) {
	got := inFlightNamed([]fakehs.Request{{Method: "GET", Path: "/x"}})
	if !strings.Contains(got, "received and not answered") {
		t.Errorf("want the meaning of in flight said; got %q", got)
	}
}
