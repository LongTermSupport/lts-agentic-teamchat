package teamsync

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/testwait"
	"github.com/LongTermSupport/lts-agentic-teamchat/matrix"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// Plan 00003 Task 3.3 unit 3a: a link with a verdict source posts the keeper's verdict to the meta
// room as an event of its own, by the poster's rule: at once when it is not below, a below after
// it has held, the current word again each period, and nothing for a seat with no reading yet.

func withVerdict(fn func() (*state.Verdict, error)) option {
	return func(c *Config) { c.Verdict = fn }
}

// verdictWords are the words of the verdict events in the meta room, oldest first.
func (w *world) verdictWords() []string {
	w.t.Helper()
	c := w.client(coord)
	_, err := c.Join(w.t.Context(), w.ids.Meta)
	check(w.t, err)
	page, err := c.Messages(w.t.Context(), w.ids.Meta, matrix.MessagesRequest{Dir: matrix.Backward, Limit: 1 << 10})
	check(w.t, err)
	var words []string
	for _, ev := range page.Chunk {
		if !strings.Contains(string(ev), `"teamchat.model_verdict"`) {
			continue
		}
		var e struct {
			Content struct {
				V struct {
					State string `json:"state"`
				} `json:"teamchat.model_verdict"`
			} `json:"content"`
		}
		check(w.t, json.Unmarshal(ev, &e))
		words = append(words, e.Content.V.State)
	}
	slices.Reverse(words)
	return words
}

// verdictsLand waits, with the clock still, for n verdict events to be in the meta room.
func (w *world) verdictsLand(t *testing.T, n int) []string {
	t.Helper()
	over := testwait.DoneWithin(t, 10*announceAnswer)
	for {
		if got := w.verdictWords(); len(got) >= n {
			return got
		}
		select {
		case <-over:
			t.Fatalf("%d verdict events in the meta room, want %d", len(w.verdictWords()), n)
		case <-time.After(announcePoll):
		}
	}
}

// startVerdictTeam starts a team whose link has the verdict source, and reads its waits and polls so
// the session never blocks on a report.
func (w *world) startVerdictTeam(t *testing.T, source func() (*state.Verdict, error)) {
	t.Helper()
	tm := w.newTeam(withReceipts(newFakeReceipts()), withVerdict(source))
	w.verdictTeam = tm
	r := w.startTeam(tm)
	w.batch()
	r.poll(t)
	waitMetaJoined(t, tm)
	go func() {
		for {
			select {
			case <-r.waits:
			case <-r.polls:
			case <-testwait.Done(t):
				return
			}
		}
	}()
}

func TestALinkPostsItsSeatsVerdictAtStart(t *testing.T) {
	w := newWorld(t)
	w.startVerdictTeam(t, func() (*state.Verdict, error) {
		return &state.Verdict{State: state.VerdictOK, AtMS: w.clk.WallMS()}, nil
	})
	if got := w.verdictsLand(t, 1); !slices.Equal(got, []string{state.VerdictOK}) {
		t.Fatalf("verdict events = %v, want one ok", got)
	}
}

// A below is posted only once it has held verdictSettle: the clock is moved on a look at a time, and
// the event is in the room at the look that completes the settle and not before.
func TestALinkPostsABelowOnlyAfterTheSettle(t *testing.T) {
	w := newWorld(t)
	w.startVerdictTeam(t, func() (*state.Verdict, error) {
		return &state.Verdict{State: state.VerdictBelow, AtMS: w.clk.WallMS()}, nil
	})
	for elapsed := time.Duration(0); elapsed < verdictSettle; elapsed += verdictLook {
		w.awaitDue(verdictLook, "verdicts")
		if got := w.verdictWords(); len(got) != 0 {
			t.Fatalf("at %v the room holds %v, a below that has not held", elapsed, got)
		}
		w.clk.Advance(verdictLook)
	}
	if got := w.verdictsLand(t, 1); !slices.Equal(got, []string{state.VerdictBelow}) {
		t.Fatalf("verdict events = %v, want one below", got)
	}
}

// looks moves the clock on n looks of the verdict loop, one after the other.
func (w *world) looks(n int) {
	w.t.Helper()
	for range n {
		w.awaitDue(verdictLook, "verdicts")
		w.clk.Advance(verdictLook)
	}
}

// A file that stays unreadable for the full hold is posted as the word unreadable, so the team is
// told and not only the log.
func TestAFileThatStaysUnreadableIsPostedAsUnreadable(t *testing.T) {
	w := newWorld(t)
	t.Cleanup(func() {
		if t.Failed() {
			t.Log(w.log.String())
		}
	})
	w.startVerdictTeam(t, func() (*state.Verdict, error) { return nil, errors.New("the verdict file could not be read") })
	w.looks(int(verdictSettle/verdictLook) - 1)
	w.awaitDue(verdictLook, "verdicts")
	if got := w.verdictWords(); len(got) != 0 {
		t.Fatalf("inside the hold the room holds %v", got)
	}
	w.clk.Advance(verdictLook)
	if got := w.verdictsLand(t, 1); !slices.Equal(got, []string{proto.ModelVerdictUnreadable}) {
		t.Fatalf("verdict events = %v, want one unreadable", got)
	}
}

// A seat with no reading yet posts nothing, never a null, and a verdict that cannot be read posts
// nothing inside the hold.
func TestALinkWithNoReadingPostsNothing(t *testing.T) {
	for name, source := range map[string]func() (*state.Verdict, error){
		"none yet":   func() (*state.Verdict, error) { return nil, state.ErrNoVerdict },
		"unreadable": func() (*state.Verdict, error) { return nil, errors.New("the verdict file could not be read") },
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			w.startVerdictTeam(t, source)
			for range 3 {
				w.awaitDue(verdictLook, "verdicts")
				w.clk.Advance(verdictLook)
			}
			w.awaitDue(verdictLook, "verdicts")
			if got := w.verdictWords(); len(got) != 0 {
				t.Fatalf("verdict events = %v, want none", got)
			}
			// The same defect is said once, not at every look.
			if n := w.log.count("the keeper's verdict could not be read"); name == "unreadable" && n != 1 || name != "unreadable" && n != 0 {
				t.Fatalf("%d log lines for an unreadable verdict over four looks, want one for it and none otherwise", n)
			}
		})
	}
}
