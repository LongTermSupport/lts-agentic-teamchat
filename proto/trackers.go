package proto

import "maps"

// The caps of the tracker series (Plan 00029): lower than the questions', in their own store key.
// The fold applies them in stream order, so every seat folding the same room holds the same
// trackers.
const (
	MaxOpenTrackers   = 32
	MaxClosedTrackers = 64
)

// QuestionRoomKeys are the typed keys an agent's post in the questions room is read under: the
// questions, their threads and the trackers.
var QuestionRoomKeys = []string{KeyQuestion, KeyThread, KeyTracker}

// IndexedTracker is one T thread of the index. It has no field that says it waits on anyone:
// LastAgentMs is the origin time of the newest agent post in the thread, and nothing counts it.
type IndexedTracker struct {
	N           int64  `json:"n"`
	EventID     string `json:"id"`
	Headline    string `json:"headline"`
	From        string `json:"from"`
	OpenedMs    int64  `json:"opened_ms"`
	LastAgentMs int64  `json:"last_agent_ms"`
	// LastHumanMs is the origin time of the newest human post in the thread, 0 for none: a
	// stamp, so the listing can show that a human posted after the last agent post.
	LastHumanMs int64 `json:"last_human_ms"`
	Closed      bool  `json:"closed"`
}

// HumanPosted is the read-only mark of Plan 00029 T1: the tracker is open and a human posted in
// it after the last agent post. It is derived from the two stamps, is no field, and no count of
// questions waiting, no bump and no digest figure reads it.
func (t IndexedTracker) HumanPosted() bool { return !t.Closed && t.LastHumanMs > t.LastAgentMs }

// trackerHumanPost stamps a human's post in a tracker's thread, true when the post is one. A
// human's plain post in the thread (the thread relation to the opening post, or a reply to it)
// is the only human act a tracker reads; the typed key is an agent's.
func (x *QuestionIndex) trackerHumanPost(ev Event, h Human) bool {
	root := h.ThreadRoot
	if root == "" {
		root = h.ReplyTo
	}
	n, ok := x.trackers.roots[root]
	if !ok {
		return false
	}
	if t := x.trackers.byNumber[n]; t != nil {
		t.LastHumanMs = max(t.LastHumanMs, ev.OriginTs)
	}
	return true
}

// trackerSeries is the index's second series: the trackers by number, the highest number counted
// and the opening post of each by event id.
type trackerSeries struct {
	highest  int64
	byNumber map[int64]*IndexedTracker
	roots    map[string]int64
}

func newTrackerSeries() trackerSeries {
	return trackerSeries{byNumber: map[int64]*IndexedTracker{}, roots: map[string]int64{}}
}

func (s trackerSeries) clone() trackerSeries {
	c := trackerSeries{highest: s.highest, byNumber: make(map[int64]*IndexedTracker, len(s.byNumber)), roots: maps.Clone(s.roots)}
	for n, t := range s.byNumber {
		held := *t
		c.byNumber[n] = &held
	}
	return c
}

func (s trackerSeries) open() int {
	n := 0
	for _, t := range s.byNumber {
		if !t.Closed {
			n++
		}
	}
	return n
}

// Tracker is T thread n, false when it is not indexed.
func (x *QuestionIndex) Tracker(n int64) (IndexedTracker, bool) {
	t, ok := x.trackers.byNumber[n]
	if !ok {
		return IndexedTracker{}, false
	}
	return *t, true
}

// TrackerNext is the number the next tracker takes.
func (x *QuestionIndex) TrackerNext() int64 { return x.trackers.highest + 1 }

// OpenTrackers is the trackers not closed.
func (x *QuestionIndex) OpenTrackers() int { return x.trackers.open() }

// trackerPost folds one agent tracker post. An opening post is counted only with the next number,
// a valid body and a free open slot; a post in the thread only in the root's thread, with the
// root's number. A post that is not counted changes nothing, as an uncounted question's does.
func (x *QuestionIndex) trackerPost(v Verdict) foldResult {
	c := v.Content
	s := &x.trackers
	if c.Relation.Kind != RelThread {
		return x.trackerOpen(v)
	}
	t, ok := s.byNumber[c.Tracker.N]
	if !ok || c.Relation.Root != t.EventID {
		return notCounted
	}
	// Folding the same post again sets the same stamp and the same state, so a replay changes
	// nothing; and the post is not kept in the agent-post list, which names question numbers.
	t.LastAgentMs = max(t.LastAgentMs, v.Event.OriginTs)
	switch {
	case c.Tracker.Close && !t.Closed:
		t.Closed = true
		x.trimTrackers()
	case c.Tracker.Reopen && t.Closed && s.open() < MaxOpenTrackers:
		t.Closed = false
	}
	return counted
}

func (x *QuestionIndex) trackerOpen(v Verdict) foldResult {
	c, s := v.Content, &x.trackers
	if held := s.byNumber[c.Tracker.N]; held != nil && held.EventID == v.Event.ID {
		return repeated
	}
	headline, err := TrackerForm(c.Tracker.N, c.Body)
	if err != nil || c.Tracker.N != s.highest+1 || s.open() >= MaxOpenTrackers {
		return notCounted
	}
	s.highest = c.Tracker.N
	s.byNumber[c.Tracker.N] = &IndexedTracker{
		N: c.Tracker.N, EventID: v.Event.ID, Headline: headline,
		From: x.indexUser(v.Event.Sender), OpenedMs: v.Event.OriginTs,
	}
	s.roots[v.Event.ID] = c.Tracker.N
	return counted
}

// trimTrackers drops the oldest closed trackers past the closed cap, lowest number first.
func (x *QuestionIndex) trimTrackers() {
	s := &x.trackers
	for {
		closed, oldest := 0, int64(0)
		for n, t := range s.byNumber {
			if t.Closed {
				closed++
				if oldest == 0 || n < oldest {
					oldest = n
				}
			}
		}
		if closed <= MaxClosedTrackers {
			return
		}
		delete(s.roots, s.byNumber[oldest].EventID)
		delete(s.byNumber, oldest)
	}
}
