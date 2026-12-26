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
// event and with which word. A word that is not below is posted at once when the word posted before it
// was below (a recovery is never held back), and at the first look; a below only after it has held
// for verdictSettle; any other changed word at most once per announce period after the first; the
// current word again each period, so the host finds it fresh; and a seat with no reading yet posts
// nothing, never a null. It reads no clock of its own: the look's time is its argument.
type verdictPoster struct {
	// last is the word last posted and lastAt when, in milliseconds; posted is whether any was.
	last   string
	lastAt int64
	sent   bool
	// belowSince is when the below now read began, while one is being read.
	belowSince int64
	belowing   bool
}

func newVerdictPoster() *verdictPoster { return &verdictPoster{} }

// step is one look at time nowMS with the keeper's verdict, nil when it has none: the word to post
// and whether to post.
func (p *verdictPoster) step(nowMS int64, v *state.Verdict) (string, bool) {
	if v == nil {
		p.belowing = false
		return "", false
	}
	word := v.State
	if word == state.VerdictBelow {
		if !p.belowing {
			p.belowing, p.belowSince = true, nowMS
		}
		if nowMS-p.belowSince < verdictSettle.Milliseconds() {
			word = p.last
		}
	} else {
		p.belowing = false
	}
	if word == "" {
		return "", false
	}
	period := proto.KitAnnouncePeriod.Milliseconds()
	recovery := word != state.VerdictBelow && p.last == state.VerdictBelow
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
