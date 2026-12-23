package proto

import (
	"errors"
	"strings"
	"testing"
)

// Plan 00029, reader step (d): the store's `trackers` key, its codec and its byte pin.

func sampleTrackersState() TrackersState {
	return TrackersState{Highest: 2, Trackers: []IndexedTracker{
		{N: 1, EventID: qid('a'), Headline: "Watch the release", From: coordID, OpenedMs: 1000, LastAgentMs: 2000, Closed: true},
		{N: 2, EventID: qid('b'), Headline: "Watch the build", From: coordID, OpenedMs: 3000, LastAgentMs: 3000, LastHumanMs: 4000},
	}}
}

func TestTheTrackersStateRoundTripsAndRefusesWhatItCannotRead(t *testing.T) {
	data, err := sampleTrackersState().Encode(testServer)
	if err != nil {
		t.Fatal(err)
	}
	back, err := DecodeTrackersState(data, testServer)
	if err != nil || len(back.Trackers) != 2 || back.Trackers[1].LastHumanMs != 4000 {
		t.Fatalf("round trip: %+v, %v", back, err)
	}
	bad := map[string]func(s *TrackersState){
		"null list":          func(s *TrackersState) { s.Trackers = nil },
		"descending numbers": func(s *TrackersState) { s.Trackers[0].N, s.Trackers[1].N = 2, 1 },
		"past highest":       func(s *TrackersState) { s.Highest = 1 },
		"bad event id":       func(s *TrackersState) { s.Trackers[0].EventID = "x" },
		"empty headline":     func(s *TrackersState) { s.Trackers[0].Headline = "" },
		"long headline":      func(s *TrackersState) { s.Trackers[0].Headline = strings.Repeat("h", MaxHeadline+1) },
		"foreign user":       func(s *TrackersState) { s.Trackers[0].From = "@x:other.example" },
		"negative stamp":     func(s *TrackersState) { s.Trackers[1].LastHumanMs = -1 },
	}
	for name, mutate := range bad {
		s := sampleTrackersState()
		mutate(&s)
		if _, err := s.Encode(testServer); !errors.Is(err, ErrQuestionsState) {
			t.Errorf("%s: err = %v, want a state refusal", name, err)
		}
	}
	if _, err := DecodeTrackersState(append(data[:len(data):len(data)], 'x'), testServer); err == nil {
		t.Error("trailing bytes were read")
	}
	if _, err := DecodeTrackersState([]byte(`{"highest":0,"trackers":[],"extra":1}`), testServer); err == nil {
		t.Error("an unknown key was read")
	}
}

func TestTheTrackersStateRefusesMoreThanItsCaps(t *testing.T) {
	over := func(open, closed int) TrackersState {
		s := TrackersState{Trackers: []IndexedTracker{}}
		for n := int64(1); n <= int64(open+closed); n++ {
			s.Trackers = append(s.Trackers, IndexedTracker{N: n, EventID: qid('a'), Headline: "h", From: coordID, Closed: int(n) <= closed})
			s.Highest = n
		}
		return s
	}
	if _, err := over(MaxOpenTrackers, MaxClosedTrackers).Encode(testServer); err != nil {
		t.Fatalf("at the caps: %v", err)
	}
	if _, err := over(MaxOpenTrackers+1, 0).Encode(testServer); err == nil {
		t.Error("33 open trackers were written")
	}
	if _, err := over(0, MaxClosedTrackers+1).Encode(testServer); err == nil {
		t.Error("65 closed trackers were written")
	}
}

// The pin: the largest record the codec can write, 96 of them and the envelope, is the bound.
func TestTheTrackersStateBoundHoldsTheWorstRecord(t *testing.T) {
	user := UserID("a"+strings.Repeat("b", 80)+".1+"+strings.Repeat("c", 20)+".podman", testServer)
	if len(user) > maxIndexedUserID {
		user = coordID
	}
	var worst int
	for _, ch := range []string{"<", "&", "\u2028", "\U0001F600", "é", "a"} {
		rec := IndexedTracker{
			N: maxSafeInt, EventID: qid('a'), Headline: strings.Repeat(ch, MaxHeadline), From: user,
			OpenedMs: maxSafeInt, LastAgentMs: maxSafeInt, LastHumanMs: maxSafeInt, Closed: true,
		}
		data, err := TrackersState{Highest: maxSafeInt, Trackers: []IndexedTracker{rec}}.Encode(testServer)
		if err != nil {
			t.Fatalf("worst record %q: %v", ch, err)
		}
		worst = max(worst, len(data)-len(`{"highest":9007199254740991,"trackers":[]}`))
	}
	if worst > MaxTrackerRecordBytes {
		t.Errorf("a record is %d bytes, past MaxTrackerRecordBytes %d", worst, MaxTrackerRecordBytes)
	}
	if want := (MaxOpenTrackers+MaxClosedTrackers)*MaxTrackerRecordBytes + 1024; MaxTrackersStateBytes != want {
		t.Errorf("MaxTrackersStateBytes = %d, want %d", MaxTrackersStateBytes, want)
	}
	t.Logf("worst record %d bytes", worst)
}

func TestTheIndexKeepsItsTrackersThroughTheirState(t *testing.T) {
	r := newQuestionRoom(t, 0)
	r.post(qid('a'), coordID, 9000, trackerOpen(1, "Watch the release"))
	r.post(qid('h'), aliceID, 8000, humanPost("still there?", threadRel(qid('a'))))
	st := r.index.TrackersState()
	if _, err := st.Encode(testServer); err != nil {
		t.Fatal(err)
	}
	r2 := newQuestionRoom(t, 0)
	if err := r2.index.LoadTrackers(st); err != nil {
		t.Fatal(err)
	}
	if got, want := r2.tracker(1), r.tracker(1); got != want || r2.index.TrackerNext() != 2 {
		t.Errorf("loaded %+v, want %+v, next %d", got, want, r2.index.TrackerNext())
	}
	r2.post(qid('c'), coordID, 7000, trackerThreadPost(1, qid('a'), `,"close":true`))
	if !r2.tracker(1).Closed {
		t.Error("a loaded tracker's root was not known to the fold")
	}
}
