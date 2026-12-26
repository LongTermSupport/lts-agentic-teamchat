package teamsync

import (
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// Plan 00003 Task 3.3 unit 3b: the words the link says of its own sight of the keeper's file,
// "unreadable" and "stale", are held like a below: one bad read among good ones posts nothing, a read
// that stays bad for the full hold does, and it replaces a standing below; a recovery to ok or
// unverified from any of the three is posted at once.

// wordStep is one look of the poster with a word the loop has already settled on: the word it posts,
// or "" for none.
func wordStep(p *verdictPoster, at time.Duration, word string) string {
	w, post := p.stepWord(ms(at), word)
	if !post {
		return ""
	}
	p.posted(ms(at), w)
	return w
}

func TestOneBadReadAmongGoodOnesPostsNothing(t *testing.T) {
	for _, bad := range []string{proto.ModelVerdictUnreadable, proto.ModelVerdictStale} {
		p := newVerdictPoster()
		if got := wordStep(p, 0, state.VerdictOK); got != state.VerdictOK {
			t.Fatalf("%s: the first reading posted %q", bad, got)
		}
		for i, word := range []string{bad, state.VerdictOK, bad} {
			at := time.Duration(i+1) * 5 * time.Second
			if got := wordStep(p, at, word); got != "" {
				t.Fatalf("%s: at %v the reading %q posted %q", bad, at, word, got)
			}
		}
	}
}

func TestABadReadThatStaysForTheHoldIsPosted(t *testing.T) {
	for _, bad := range []string{proto.ModelVerdictUnreadable, proto.ModelVerdictStale} {
		p := newVerdictPoster()
		wordStep(p, 0, state.VerdictOK)
		// The bad read begins a hold before the period ends, so the period's limit and the hold
		// meet at the period: a changed word is posted at most once per period, and only held.
		start := proto.KitAnnouncePeriod - verdictSettle
		for _, at := range []time.Duration{start, start + 5*time.Second, start + verdictSettle - time.Second} {
			if got := wordStep(p, at, bad); got != "" {
				t.Fatalf("%s: at %v a bad read not yet held posted %q", bad, at, got)
			}
		}
		if got := wordStep(p, start+verdictSettle, bad); got != bad {
			t.Fatalf("%s: a bad read held for the full hold posted %q", bad, got)
		}
	}
}

// A standing below is not replaced inside the hold, and a read that stays bad for the full hold does
// replace it, so a keeper that stopped does not hold a seat demoted for good.
func TestAStandingBelowIsReplacedByABadReadOnlyAfterTheHold(t *testing.T) {
	for _, bad := range []string{proto.ModelVerdictUnreadable, proto.ModelVerdictStale} {
		p := newVerdictPoster()
		wordStep(p, 0, state.VerdictBelow)
		if got := wordStep(p, verdictSettle, state.VerdictBelow); got != state.VerdictBelow {
			t.Fatalf("%s: the held below posted %q", bad, got)
		}
		start := verdictSettle + proto.KitAnnouncePeriod
		if got := wordStep(p, start, bad); got != state.VerdictBelow {
			t.Fatalf("%s: the first bad read after a period posted %q, want the standing below again", bad, got)
		}
		if got := wordStep(p, start+verdictSettle-time.Second, bad); got != "" {
			t.Fatalf("%s: inside the hold posted %q", bad, got)
		}
		if got := wordStep(p, start+verdictSettle, bad); got != "" {
			t.Fatalf("%s: a changed word right after the hold posted %q, inside the period of the last post", bad, got)
		}
		if got := wordStep(p, start+proto.KitAnnouncePeriod, bad); got != bad {
			t.Fatalf("%s: after the hold and the period posted %q, want the bad word", bad, got)
		}
	}
}

func TestARecoveryFromABadWordIsPostedAtOnce(t *testing.T) {
	for _, bad := range []string{proto.ModelVerdictUnreadable, proto.ModelVerdictStale} {
		for _, good := range []string{state.VerdictOK, state.VerdictUnverified} {
			p := newVerdictPoster()
			wordStep(p, 0, bad)
			if got := wordStep(p, verdictSettle, bad); got != bad {
				t.Fatalf("%s: the held bad word posted %q", bad, got)
			}
			if got := wordStep(p, verdictSettle+5*time.Second, good); got != good {
				t.Fatalf("%s then %s: the recovery inside the period posted %q, want it at once", bad, good, got)
			}
		}
	}
}

// A seat that was ok is not posted stale while its keeper keeps refreshing: the loop settles the word
// from the file, and the poster posts what it is given; a no-reading look posts nothing.
func TestANoReadingLookPostsNothingAndForgetsAHold(t *testing.T) {
	p := newVerdictPoster()
	wordStep(p, 0, proto.ModelVerdictStale)
	if got := wordStep(p, 30*time.Second, ""); got != "" {
		t.Fatalf("a no-reading look posted %q", got)
	}
	if got := wordStep(p, verdictSettle, proto.ModelVerdictStale); got != "" {
		t.Fatalf("a stale read begun again after a no-reading look posted %q before the hold", got)
	}
}
