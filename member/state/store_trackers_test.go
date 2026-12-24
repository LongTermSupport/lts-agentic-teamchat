package state

import (
	"reflect"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// Plan 00029, reader step (d): the store's `trackers` key, beside `questions` and absent from a
// store written before it.

func trackersKey() *proto.TrackersState {
	return &proto.TrackersState{Highest: 1, Trackers: []proto.IndexedTracker{
		{N: 1, EventID: eventID(41), Headline: "Watch the release", From: agentID, OpenedMs: 1_760_000_000_000, LastAgentMs: 1_760_000_100_000, LastHumanMs: 1_760_000_200_000},
	}}
}

func TestTheStoreHoldsTheTrackersKeyAndLeavesItOutWhenThereIsNone(t *testing.T) {
	s := questionsStore(t)
	data, err := s.encode()
	check(t, err)
	if strings.Contains(string(data), `"trackers"`) {
		t.Fatalf("a store with no trackers wrote the key: %s", data)
	}
	s.Trackers = trackersKey()
	data, err = s.encode()
	check(t, err)
	back, err := DecodeStore(data)
	check(t, err)
	if !reflect.DeepEqual(back.Trackers, s.Trackers) {
		t.Errorf("trackers read back as %+v, want %+v", back.Trackers, s.Trackers)
	}
	again, err := back.encode()
	check(t, err)
	if string(again) != string(data) {
		t.Errorf("the round trip changed the store:\n%s\n%s", data, again)
	}
}

func TestTheStoreRefusesATrackersKeyThatIsNotValid(t *testing.T) {
	s := questionsStore(t)
	s.Trackers = trackersKey()
	s.Trackers.Trackers[0].EventID = "not an event id"
	if _, err := s.encode(); err == nil || !strings.Contains(err.Error(), "trackers") {
		t.Errorf("an invalid trackers key was written: %v", err)
	}
}
