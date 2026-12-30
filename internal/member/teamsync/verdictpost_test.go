package teamsync

import (
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// Plan 00003 Task 3.3 unit 3a: the link posts the keeper's verdict to the meta room as an event of
// its own. A reading that is not below is posted at once and a below only after the same below has
// held for verdictSettle; a changed word is posted at most once per announce period after the first,
// the current word again each period, and a seat with no reading yet posts nothing, never a null.

func ms(d time.Duration) int64 { return d.Milliseconds() }

func verdictOf(word string) *state.Verdict { return &state.Verdict{State: word} }

// step is one look of the poster: the word it posts, or "" for none.
func step(p *verdictPoster, at time.Duration, v *state.Verdict) string {
	word, post := p.step(ms(at), v)
	if !post {
		return ""
	}
	p.posted(ms(at), word)
	return word
}

// A post that failed is not a post: the word is offered again at the next look, and the period's
// limit does not hold it back.
func TestAPostThatFailedIsOfferedAgain(t *testing.T) {
	p := newVerdictPoster()
	ok := verdictOf(state.VerdictOK)
	for _, at := range []time.Duration{0, 5 * time.Second, 10 * time.Second} {
		if word, post := p.step(ms(at), ok); !post || word != state.VerdictOK {
			t.Fatalf("at %v offered %q, %v", at, word, post)
		}
	}
	p.posted(ms(15*time.Second), state.VerdictOK)
	if _, post := p.step(ms(20*time.Second), ok); post {
		t.Fatal("offered again right after a post")
	}
}

func TestAFirstReadingThatIsNotBelowIsPostedAtOnce(t *testing.T) {
	for _, word := range []string{state.VerdictOK, state.VerdictUnverified} {
		p := newVerdictPoster()
		if got := step(p, 0, verdictOf(word)); got != word {
			t.Errorf("%s: posted %q", word, got)
		}
	}
}

func TestASeatWithNoReadingYetPostsNothing(t *testing.T) {
	p := newVerdictPoster()
	for _, at := range []time.Duration{0, time.Minute, proto.KitAnnouncePeriod, 3 * proto.KitAnnouncePeriod} {
		if got := step(p, at, nil); got != "" {
			t.Errorf("at %v posted %q with no reading", at, got)
		}
	}
}

func TestABelowIsPostedOnlyAfterItHasHeld(t *testing.T) {
	p := newVerdictPoster()
	below := verdictOf(state.VerdictBelow)
	for _, at := range []time.Duration{0, 5 * time.Second, verdictSettle - time.Second} {
		if got := step(p, at, below); got != "" {
			t.Fatalf("at %v a below not yet held posted %q", at, got)
		}
	}
	if got := step(p, verdictSettle, below); got != state.VerdictBelow {
		t.Fatalf("at the settle a held below posted %q", got)
	}
}

func TestABelowThatDoesNotHoldIsNotPosted(t *testing.T) {
	p := newVerdictPoster()
	// A below that returns to ok before the settle posts none, and the settle starts again when
	// the below does. Nothing was posted before, so the period's limit holds nothing back here: the
	// settle alone keeps a below from being posted.
	readings := []struct {
		at   time.Duration
		v    *state.Verdict
		want string
	}{
		{0, verdictOf(state.VerdictBelow), ""},
		{5 * time.Second, verdictOf(state.VerdictBelow), ""},
		{30 * time.Second, verdictOf(state.VerdictOK), state.VerdictOK},
		{40 * time.Second, verdictOf(state.VerdictBelow), ""},
		{95 * time.Second, verdictOf(state.VerdictBelow), ""},
	}
	for _, r := range readings {
		if got := step(p, r.at, r.v); got != r.want {
			t.Fatalf("at %v posted %q, want %q: a below that did not hold, or one held under a minute since it began again", r.at, got, r.want)
		}
	}
}

func TestAChangedWordIsPostedAtMostOncePerPeriod(t *testing.T) {
	p := newVerdictPoster()
	if got := step(p, 0, verdictOf(state.VerdictOK)); got != state.VerdictOK {
		t.Fatalf("the first reading posted %q", got)
	}
	below := verdictOf(state.VerdictBelow)
	for _, at := range []time.Duration{5 * time.Second, 2 * verdictSettle, proto.KitAnnouncePeriod - time.Second} {
		if got := step(p, at, below); got != "" {
			t.Fatalf("at %v a change inside the period posted %q", at, got)
		}
	}
	if got := step(p, proto.KitAnnouncePeriod, below); got != state.VerdictBelow {
		t.Fatalf("at the period the held below posted %q", got)
	}
}

// A recovery is not held to the period: a word that is not below is posted at once, so a seat that was
// below and is ok again does not keep showing below on the host for the rest of the period. Only the
// word it recovers from is released; the ok it posts then is held to the period like any other.
func TestARecoveryFromBelowIsPostedAtOnce(t *testing.T) {
	p := newVerdictPoster()
	ok, below := verdictOf(state.VerdictOK), verdictOf(state.VerdictBelow)
	if got := step(p, 0, ok); got != state.VerdictOK {
		t.Fatalf("the first reading posted %q", got)
	}
	if got := step(p, 5*time.Second, below); got != "" {
		t.Fatalf("a below first read posted %q before it held", got)
	}
	if got := step(p, proto.KitAnnouncePeriod, below); got != state.VerdictBelow {
		t.Fatalf("the held below posted %q at the period", got)
	}
	if got := step(p, proto.KitAnnouncePeriod+5*time.Second, ok); got != state.VerdictOK {
		t.Fatalf("the recovery inside the period posted %q, want ok at once", got)
	}
	if got := step(p, proto.KitAnnouncePeriod+10*time.Second, ok); got != "" {
		t.Fatalf("the recovered ok posted again %q inside the period", got)
	}
}

func TestTheCurrentWordIsPostedAgainEachPeriod(t *testing.T) {
	p := newVerdictPoster()
	ok := verdictOf(state.VerdictOK)
	if got := step(p, 0, ok); got != state.VerdictOK {
		t.Fatalf("the first reading posted %q", got)
	}
	if got := step(p, proto.KitAnnouncePeriod-time.Second, ok); got != "" {
		t.Fatalf("before the period posted %q", got)
	}
	if got := step(p, proto.KitAnnouncePeriod, ok); got != state.VerdictOK {
		t.Fatalf("at the period posted %q", got)
	}
	if got := step(p, proto.KitAnnouncePeriod+time.Second, ok); got != "" {
		t.Fatalf("a second after the repost posted %q", got)
	}
}

// A below that stays posted is posted again each period, so it stays fresh for the host.
func TestAHeldBelowIsPostedAgainEachPeriod(t *testing.T) {
	p := newVerdictPoster()
	below := verdictOf(state.VerdictBelow)
	step(p, 0, below)
	if got := step(p, verdictSettle, below); got != state.VerdictBelow {
		t.Fatalf("the held below posted %q", got)
	}
	if got := step(p, verdictSettle+proto.KitAnnouncePeriod, below); got != state.VerdictBelow {
		t.Fatalf("a period later posted %q", got)
	}
}
