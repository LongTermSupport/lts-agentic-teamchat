package proto

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
)

// MaxTrackerRecordBytes is the largest one tracker record the codec writes, with room over the
// worst headline (120 code points of the character the codec writes longest, 6 bytes each as an
// escape, which is more than an astral code point written raw); the worst measured is 973 and
// a test pins the bound.
const MaxTrackerRecordBytes = 1_024

// MaxTrackersStateBytes bounds the store's `trackers` key: every record the caps allow and the
// envelope.
const MaxTrackersStateBytes = (MaxOpenTrackers+MaxClosedTrackers)*MaxTrackerRecordBytes + 1_024

// TrackersState is the store's `trackers` key: the tracker series' highest number and its
// records, in number order. It has its own key so the questions key's cap is not touched.
type TrackersState struct {
	Highest  int64            `json:"highest"`
	Trackers []IndexedTracker `json:"trackers"`
}

// Encode is the key's compact JSON, refused unless DecodeTrackersState reads it back.
func (s TrackersState) Encode(server string) ([]byte, error) {
	data, err := json.Marshal(s)
	if err != nil {
		return nil, &QuestionsStateError{Code: CodeSchema, Rule: "a value that is not set or not of its grammar"}
	}
	if _, err := DecodeTrackersState(data, server); err != nil {
		return nil, err
	}
	return data, nil
}

// DecodeTrackersState decodes the key as DecodeQuestionsState does its own: its cap, strict
// JSON, no key it does not have, an exact round trip, and then Check.
func DecodeTrackersState(data []byte, server string) (TrackersState, error) {
	fail := func(code, rule string) (TrackersState, error) {
		return TrackersState{}, &QuestionsStateError{Code: code, Rule: rule}
	}
	if len(data) > MaxTrackersStateBytes {
		return fail(CodeSchema, fmt.Sprintf("larger than its cap of %d bytes", MaxTrackersStateBytes))
	}
	v, err := Parse(data)
	if syntax, ok := errors.AsType[*SyntaxError](err); ok {
		return fail(CodeJSON, syntax.Error())
	}
	if v.Kind() != KindObject {
		return fail(CodeSchema, "not an object")
	}
	var s TrackersState
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if dec.Decode(&s) != nil {
		return fail(CodeSchema, "a key it does not have, or a value not of its key's type")
	}
	if !sameJSON(s, v) {
		return fail(CodeSchema, "a key missing or in another case")
	}
	if err := s.Check(server); err != nil {
		return TrackersState{}, err
	}
	return s, nil
}

// Check is the state's grammar: ascending numbers up to the highest, the caps, valid ids and text.
func (s TrackersState) Check(server string) error {
	c := &stateRules{}
	c.need(s.Highest >= 0 && s.Highest <= maxSafeInt, "highest is negative or past 2^53")
	c.need(s.Trackers != nil, "trackers is null")
	open, closed, last := 0, 0, int64(0)
	for _, t := range s.Trackers {
		c.need(t.N > last, "tracker numbers are not ascending and distinct from 1")
		c.need(t.N <= s.Highest, "a tracker's number is past the highest")
		last = t.N
		if t.Closed {
			closed++
		} else {
			open++
		}
		t.check(c, server)
	}
	c.need(open <= MaxOpenTrackers, "more than 32 trackers are not closed")
	c.need(closed <= MaxClosedTrackers, "more than 64 trackers are closed")
	return c.err()
}

func (t IndexedTracker) check(c *stateRules, server string) {
	c.need(ValidEventID(t.EventID), "a tracker's id is not an event id")
	c.need(headlineRunes(t.Headline) >= 1 && headlineRunes(t.Headline) <= MaxHeadline, "a tracker's headline is not 1 to 120 code points")
	c.need(validIndexUserOf(t.From, server), "a tracker's from is not a user id of the server")
	c.need(t.OpenedMs >= 0 && t.OpenedMs <= maxSafeInt, "opened_ms is out of range")
	c.need(t.LastAgentMs >= 0 && t.LastAgentMs <= maxSafeInt, "last_agent_ms is out of range")
	c.need(t.LastHumanMs >= 0 && t.LastHumanMs <= maxSafeInt, "last_human_ms is out of range")
}

// TrackersState is the series' bounded state, a copy, in number order.
func (x *QuestionIndex) TrackersState() TrackersState {
	s := TrackersState{Highest: x.trackers.highest, Trackers: []IndexedTracker{}}
	for n := int64(1); n <= x.trackers.highest; n++ {
		if t, ok := x.trackers.byNumber[n]; ok {
			s.Trackers = append(s.Trackers, *t)
		}
	}
	return s
}

// LoadTrackers replaces the series with a stored state, refused unless it passes Check. The
// opening posts' lookup is rebuilt from it.
func (x *QuestionIndex) LoadTrackers(s TrackersState) error {
	if err := s.Check(x.server); err != nil {
		return err
	}
	series := newTrackerSeries()
	series.highest = s.Highest
	for _, t := range s.Trackers {
		held := t
		series.byNumber[t.N] = &held
		series.roots[t.EventID] = t.N
	}
	x.trackers = series
	return nil
}
