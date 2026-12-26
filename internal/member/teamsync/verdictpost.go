package teamsync

import (
	"time"

	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// verdictSettle is how long the same below must hold before the link posts it. The keeper judges
// the model every few seconds and writes a verdict on the first reading it judges, so a model
// shown for a moment at start could read as below; a below posts only once it has held this long.
// It is a stated choice, not a measured one: a minute is many readings and a short wait against
// the thirty minutes a verdict is believed.
const verdictSettle = time.Minute

// verdictPoster decides, from the keeper's verdict at each look, whether the link posts a verdict
// event and with which word. A word that is not held (ok, unverified) is posted at once when the
// word posted before it was a held one (a recovery is never held back), and at the first look. A
// held word (below, and the link's own unreadable and stale) is posted only after it has held for
// verdictSettle, and a standing word is not replaced by a held one inside that time. Any other
// changed word is posted at most once per announce period after the first, and the current word
// again each period, so the host finds it fresh. A seat with no reading yet posts nothing, never a
// null. It reads no clock of its own: the look's time is its argument.
type verdictPoster struct {
	// last is the word last posted and lastAt when, in milliseconds; posted is whether any was.
	last   string
	lastAt int64
	sent   bool
	// held is the word of the held kind now being read and heldSince when it began, while one is.
	held      string
	heldSince int64
}

func newVerdictPoster() *verdictPoster { return &verdictPoster{} }

// carriedHold is the hold a new session starts with, from the one the last session left: held since
// heldSince, the last look of that session at lastLook, this session's first look at now (all
// milliseconds of the monotonic clock). A gap longer than verdictSettle between the two looks means
// the word was not watched for that long, so the hold starts over: a word is never posted from the
// first look after such a gap on the strength of a hold begun before it.
func carriedHold(held string, heldSince, lastLook, now int64) (string, int64) {
	if held == "" || now-lastLook > verdictSettle.Milliseconds() {
		return "", 0
	}
	return held, heldSince
}

// holdsBeforePost is whether word is one that is posted only after it has held for verdictSettle:
// below, and the two words the link says of its own sight of the keeper's file.
func holdsBeforePost(word string) bool {
	return word == state.VerdictBelow || proto.ModelVerdictIsProblem(word)
}

// step is one look at time nowMS with the keeper's verdict, nil when it has none: the word to post
// and whether to post.
func (p *verdictPoster) step(nowMS int64, v *state.Verdict) (string, bool) {
	if v == nil {
		return p.stepWord(nowMS, "")
	}
	return p.stepWord(nowMS, v.State)
}

// stepWord is one look at time nowMS with the word the link settled on, "" when there is no reading.
func (p *verdictPoster) stepWord(nowMS int64, word string) (string, bool) {
	switch {
	case word == "":
		p.held = ""
		return "", false
	case holdsBeforePost(word):
		if p.held != word {
			p.held, p.heldSince = word, nowMS
		}
		if nowMS-p.heldSince < verdictSettle.Milliseconds() {
			word = p.last
		}
	default:
		p.held = ""
	}
	if word == "" {
		return "", false
	}
	period := proto.KitAnnouncePeriod.Milliseconds()
	recovery := !holdsBeforePost(word) && holdsBeforePost(p.last)
	if p.sent && nowMS-p.lastAt < period && !recovery {
		return "", false
	}
	return word, true
}

// posted records that the word was posted at nowMS. A post that failed is not recorded, so the word
// is offered again at the next look.
func (p *verdictPoster) posted(nowMS int64, word string) {
	p.last, p.lastAt, p.sent = word, nowMS, true
}
