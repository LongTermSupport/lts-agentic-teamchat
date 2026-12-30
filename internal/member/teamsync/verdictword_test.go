package teamsync

import (
	"errors"
	"fmt"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// Plan 00003 Task 3.3 unit 3b: what the link settles on from the keeper's file at one look. The bound
// is the host's own, proto.ModelVerdictFresh, and the slack for a stamp ahead of the clock is one poll
// of the keeper; both are the real values.
func TestWhatTheLinkSettlesOnFromTheKeepersFile(t *testing.T) {
	const now = int64(10_000_000_000)
	fresh, slack := proto.ModelVerdictFresh.Milliseconds(), verdictAheadSlack.Milliseconds()
	at := func(ms int64) *state.Verdict { return &state.Verdict{State: state.VerdictOK, AtMS: ms} }
	for _, row := range []struct {
		name     string
		v        *state.Verdict
		err      error
		want     string
		wantSaid bool
	}{
		{"no verdict yet is no reading and says nothing", nil, state.ErrNoVerdict, "", false},
		{"no verdict yet, wrapped, is the same", nil, fmt.Errorf("link: %w", state.ErrNoVerdict), "", false},
		{"a file that cannot be read is unreadable", nil, errors.New("the file is cut short"), proto.ModelVerdictUnreadable, true},
		{"a fresh verdict is its own word", at(now - 1), nil, state.VerdictOK, false},
		{"a verdict exactly at the bound is fresh", at(now - fresh), nil, state.VerdictOK, false},
		{"a verdict past the bound is stale", at(now - fresh - 1), nil, proto.ModelVerdictStale, true},
		{"a stamp ahead by the slack is fresh", at(now + slack), nil, state.VerdictOK, false},
		{"a stamp ahead by more than the slack is stale", at(now + slack + 1), nil, proto.ModelVerdictStale, true},
	} {
		t.Run(row.name, func(t *testing.T) {
			word, said := verdictWord(row.v, row.err, now)
			if word != row.want || (said != "") != row.wantSaid {
				t.Fatalf("word %q, said %q; want %q, said %v", word, said, row.want, row.wantSaid)
			}
		})
	}
}

// The text said of a stale file is the same each look, so the log says it once for as long as it
// stays so.
func TestTheTextSaidOfAStaleFileDoesNotChangeBetweenLooks(t *testing.T) {
	v := &state.Verdict{State: state.VerdictOK, AtMS: 1}
	_, first := verdictWord(v, nil, proto.ModelVerdictFresh.Milliseconds()+100)
	_, second := verdictWord(v, nil, proto.ModelVerdictFresh.Milliseconds()+5_000)
	if first == "" || first != second {
		t.Fatalf("said %q then %q", first, second)
	}
}

// lookWords is the words the loop posts over the looks from 0 to forMS, one each verdictLook, with
// the real constants: at each look the file is the one stamp gives at that time, the word is the
// link's, and the poster decides. It is the loop's own steps without the session around them.
func lookWords(forMS int64, stamp func(now int64) *state.Verdict) []string {
	p := newVerdictPoster()
	var posted []string
	for now := int64(0); now <= forMS; now += verdictLook.Milliseconds() {
		word, _ := verdictWord(stamp(now), nil, now)
		if w, post := p.stepWord(now, word); post {
			posted = append(posted, w)
			p.posted(now, w)
		}
	}
	return posted
}

// A keeper that stopped, leaving its file as it was, is told to the team: nothing but ok is posted
// while the file is inside the bound, and the word stale is posted once the bound, the hold and the
// period limit have gone by. A seat whose keeper refreshed within the bound is never posted stale.
func TestAKeeperThatStoppedIsToldToTheTeamAsStale(t *testing.T) {
	bound := proto.ModelVerdictFresh.Milliseconds()
	inside := lookWords(bound, func(int64) *state.Verdict { return &state.Verdict{State: state.VerdictOK, AtMS: 0} })
	for _, w := range inside {
		if w != state.VerdictOK {
			t.Fatalf("up to the bound the loop posted %v, a file inside the bound posted a word that is not ok", inside)
		}
	}
	after := lookWords(bound+(verdictSettle+proto.KitAnnouncePeriod).Milliseconds(), func(int64) *state.Verdict {
		return &state.Verdict{State: state.VerdictOK, AtMS: 0}
	})
	if len(after) == 0 || after[len(after)-1] != proto.ModelVerdictStale {
		t.Fatalf("a keeper that stopped is told to the team as %v, want the last word stale", after)
	}
}

// A keeper that refreshes its file each announce period, as the real one does, is never posted stale
// over many periods, with the real bound and the real hold.
func TestAHeartbeatingKeeperIsNeverPostedStale(t *testing.T) {
	period := proto.KitAnnouncePeriod.Milliseconds()
	posted := lookWords(12*period, func(now int64) *state.Verdict {
		return &state.Verdict{State: state.VerdictOK, AtMS: now / period * period}
	})
	if len(posted) < 12 {
		t.Fatalf("over twelve periods the loop posted %v, want an ok each period", posted)
	}
	for _, w := range posted {
		if w != state.VerdictOK {
			t.Fatalf("a keeper that refreshes each period is posted %v", posted)
		}
	}
}

// A keeper that refreshes its file each announce period, and a poll late at worst, is never read as
// stale with the real bound: a seat whose keeper refreshed within the bound is never posted stale.
func TestAHealthyKeepersHeartbeatNeverMakesAStaleWord(t *testing.T) {
	period := proto.KitAnnouncePeriod.Milliseconds()
	if period+verdictAheadSlack.Milliseconds() >= proto.ModelVerdictFresh.Milliseconds() {
		t.Fatal("a refresh each period plus a poll is not inside the bound")
	}
	v := &state.Verdict{State: state.VerdictOK, AtMS: 0}
	for _, now := range []int64{period, period + verdictAheadSlack.Milliseconds()} {
		word, said := verdictWord(v, nil, now)
		if word != state.VerdictOK || said != "" {
			t.Fatalf("a file judged %d ms ago read as %q, said %q", now, word, said)
		}
	}
}
