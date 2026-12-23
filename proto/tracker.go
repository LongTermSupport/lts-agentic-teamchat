package proto

import (
	"strconv"
	"strings"
)

// KeyTracker is `teamchat.tracker` (Plan 00029): a post of a T thread, the questions room's second
// series. A tracker's object carries its number and nothing else, so no field of it can say that
// the tracker waits on anyone.
const KeyTracker = "teamchat.tracker"

// TrackerKeys are the typed keys a tracker post is read under: the questions room reads them
// beside QuestionKeys, and no other room takes the key.
var TrackerKeys = []string{KeyTracker}

// Tracker is `teamchat.tracker`: the number of the T thread the post opens or is in, and, on a
// post in the thread, whether it closes or reopens the thread (never both). No field names a
// human, a wait or a reason.
type Tracker struct {
	N             int64
	Close, Reopen bool
}

// TrackerName is a T thread's name in a body and in speech: T followed by its number.
func TrackerName(n int) string { return "T" + strconv.Itoa(n) }

// TrackerForm is a tracker post's body form: T<n> and a space, then a headline of one to
// MaxHeadline code points, in at most MaxQuestionBody bytes. It gives the headline.
func TrackerForm(n int64, body string) (string, error) {
	text, named := strings.CutPrefix(body, TrackerName(int(n))+" ")
	switch {
	case !named:
		return "", refused(ReasonBody, "the body starts T<n> and a space")
	case len(body) > MaxQuestionBody:
		return "", refused(ReasonBody, tooLarge("tracker", len(body), MaxQuestionBody))
	}
	return Headline(text)
}

func decodeTrackerObject(c *Content, obj Value) string {
	f := readFields(obj, ReasonSchema)
	t := Tracker{
		N:      f.integer("n", true, 0, ReasonSchema),
		Close:  f.boolean("close", false, ReasonSchema),
		Reopen: f.boolean("reopen", false, ReasonSchema),
	}
	threaded := c.Relation.Kind == RelThread
	switch {
	case f.rule != "" || !onlyKeys(obj, "v", "n", "kit", "close", "reopen"):
		return ReasonSchema
	case t.N < 1 || t.N > MaxQuestionN || t.Close && t.Reopen:
		return ReasonSchema
	case !threaded && (t.Close || t.Reopen || !strings.HasPrefix(c.Body, TrackerName(int(t.N))+" ")):
		return ReasonSchema
	case threaded && c.Body == "":
		return ReasonSchema
	case len(c.Body) > MaxQuestionBody:
		return ReasonSize
	}
	c.Tracker = t
	return ""
}
