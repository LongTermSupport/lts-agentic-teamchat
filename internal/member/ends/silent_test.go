package ends

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/deliver"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/team"
	"github.com/LongTermSupport/lts-agentic-teamchat/matrix"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

const silentEpisodeMS = 1_760_000_123_456

func silentNotice(reason string) team.SilentNotice {
	return team.SilentNotice{Reason: reason, Text: "no sign of life for 15 minutes; 2 deliveries unproven", EpisodeMS: silentEpisodeMS}
}

// silentIn is every silent notice main holds, newest first, as content.
func (w *world) silentIn(t *testing.T) []proto.Content {
	t.Helper()
	page, err := w.client(t, coord).Messages(t.Context(), w.main, matrix.MessagesRequest{Dir: matrix.Backward, Limit: 1000})
	if err != nil {
		t.Fatal(err)
	}
	var out []proto.Content
	for _, raw := range page.Chunk {
		v, err := proto.Parse(raw)
		if err != nil {
			t.Fatal(err)
		}
		content, ok := v.Get("content")
		if !ok {
			continue
		}
		if dc, reason := proto.DecodeContent(content, []string{proto.KeyNotice}); reason == "" && dc.Notice.Event == proto.EventSilent {
			out = append(out, dc)
		}
	}
	return out
}

// The silent notice goes to the coordinator alone, never to the humans, and a second post of the
// same episode is the same event.
func TestSilentGoesToTheCoordinatorOnlyAndOncePerEpisode(t *testing.T) {
	w := newWorld(t)
	f := newEnds(t, nil)
	n := w.notices(t, worker, true)
	for range 2 {
		if err := f.e.Silent(t.Context(), teamOf(t, teamID), n, silentNotice(proto.SilentReasons[0])); err != nil {
			t.Fatalf("Silent: %v", err)
		}
	}
	got := w.silentIn(t)
	if len(got) != 1 {
		t.Fatalf("%d silent notices in main, want 1", len(got))
	}
	nt := got[0].Notice
	if nt.Subject != user(worker) || nt.Reason != "unacknowledged" || !slices.Equal(nt.To, []string{user(coord)}) {
		t.Fatalf("notice %+v", nt)
	}
	sent := w.sentTxns()
	if len(sent) != 2 || sent[0] != sent[1] || sent[0] != silentTxn(worker, silentEpisodeMS) || !strings.HasPrefix(sent[0], "tc-silent-") {
		t.Fatalf("txns %v", sent)
	}
}

// A silent coordinator has no one above it: the humans are told.
func TestSilentCoordinatorTellsTheHumans(t *testing.T) {
	w := newWorld(t)
	f := newEnds(t, nil)
	if err := f.e.Silent(t.Context(), teamOf(t, teamID), w.notices(t, coord, true), silentNotice(proto.SilentReasons[1])); err != nil {
		t.Fatalf("Silent: %v", err)
	}
	got := w.silentIn(t)
	if len(got) != 1 || !slices.Equal(got[0].Notice.To, []string{user("alice")}) || got[0].Notice.Reason != "hooks-refused" {
		t.Fatalf("got %+v", got)
	}
}

// A silent coordinator in a team with no humans has no one to tell: that is an error to be shown
// and retried, never a notice posted to nobody.
func TestSilentWithNoOneToTellIsAnError(t *testing.T) {
	w := newWorld(t)
	w.roster.Humans = nil
	f := newEnds(t, nil)
	if err := f.e.Silent(t.Context(), teamOf(t, teamID), w.notices(t, coord, true), silentNotice(proto.SilentReasons[1])); err == nil {
		t.Fatal("Silent posted, or returned nil, with no one to tell")
	}
	if len(w.silentIn(t)) != 0 {
		t.Fatal("a notice to nobody was posted")
	}
}

// The body carries the notice's text after the member's handle.
func TestSilentBodyCarriesTheText(t *testing.T) {
	w := newWorld(t)
	f := newEnds(t, nil)
	if err := f.e.Silent(t.Context(), teamOf(t, teamID), w.notices(t, worker, true), silentNotice("unacknowledged")); err != nil {
		t.Fatalf("Silent: %v", err)
	}
	page, err := w.client(t, coord).Messages(t.Context(), w.main, matrix.MessagesRequest{Dir: matrix.Backward, Limit: 1000})
	if err != nil {
		t.Fatal(err)
	}
	for _, raw := range page.Chunk {
		if strings.Contains(string(raw), silentNotice("").Text) {
			return
		}
	}
	t.Fatal("no message carries the text")
}

// A reason outside the closed set is refused by the composer, not posted.
func TestSilentRefusesAnUnknownReason(t *testing.T) {
	w := newWorld(t)
	f := newEnds(t, nil)
	if err := f.e.Silent(t.Context(), teamOf(t, teamID), w.notices(t, worker, true), silentNotice("deaf")); err == nil {
		t.Fatal("Silent accepted a reason outside proto.SilentReasons")
	}
	if len(w.silentIn(t)) != 0 {
		t.Fatal("a refused notice was posted")
	}
}

// A seat that cannot be told apart from a failed send returns the send's error.
func TestSilentReturnsTheSendError(t *testing.T) {
	w := newWorld(t)
	f := newEnds(t, nil)
	n := w.notices(t, worker, true)
	n.sendErr = errors.New("down")
	if err := f.e.Silent(t.Context(), teamOf(t, teamID), n, silentNotice("unacknowledged")); err == nil {
		t.Fatal("a failed send was not returned")
	}
}

// Task 2.7 from the post to the page: the coordinator reads the notice in main and the delivery
// built from it shows the event, its gloss and the reason.
func TestSilentRendersInTheCoordinatorsDelivery(t *testing.T) {
	w := newWorld(t)
	f := newEnds(t, nil)
	if err := f.e.Silent(t.Context(), teamOf(t, teamID), w.notices(t, worker, true), silentNotice("unacknowledged")); err != nil {
		t.Fatalf("Silent: %v", err)
	}
	got := w.silentIn(t)
	if len(got) != 1 {
		t.Fatalf("%d silent notices", len(got))
	}
	names := func(userID string) (string, string) {
		switch userID {
		case user(coord):
			return coord, proto.RoleCoordinator
		case user(worker):
			return worker, proto.RoleWorker
		}
		return "Not A Name", ""
	}
	item := deliver.Item{
		Pending: state.Pending{ID: "$" + strings.Repeat("s", 43), Room: proto.PurposeMain, Item: "notice", SentMS: silentEpisodeMS, From: user(worker)},
		Verdict: &proto.Verdict{Content: got[0]},
	}
	built, err := deliver.Build(teamOf(t, teamID), coord, []deliver.Item{item}, deliver.Facts{}, names, func() (string, error) { return "3f9c2a71", nil })
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	for _, want := range []string{"event: silent (the member reports its own session has gone silent)", "reason: unacknowledged"} {
		if !strings.Contains(built.Text, want) {
			t.Fatalf("delivery lacks %q:\n%s", want, built.Text)
		}
	}
}

// Another seat or another episode is another transaction.
func TestSilentTxnDiffersBySeatAndEpisode(t *testing.T) {
	a, b, c := silentTxn(worker, 1), silentTxn(other, 1), silentTxn(worker, 2)
	if a == b || a == c || b == c || len(a) > 64 {
		t.Fatalf("txns %q %q %q", a, b, c)
	}
}

// The notice carries the structured detail the coordinator's delivery shows, and a detail the
// strict decoder refuses is not posted.
func TestSilentCarriesItsDetail(t *testing.T) {
	w := newWorld(t)
	f := newEnds(t, nil)
	s := silentNotice("unacknowledged")
	s.Detail = &proto.SilentDetail{Oldest: "3f9c2a71", Unproven: 2, SilentMin: 15, GrewMin: 1, HookMin: proto.NotSeen, ToolMin: 3}
	if err := f.e.Silent(t.Context(), teamOf(t, teamID), w.notices(t, worker, true), s); err != nil {
		t.Fatalf("Silent: %v", err)
	}
	got := w.silentIn(t)
	if len(got) != 1 || got[0].Notice.Silent == nil || *got[0].Notice.Silent != *s.Detail {
		t.Fatalf("got %+v", got)
	}
	bad := silentNotice("unacknowledged")
	bad.EpisodeMS++
	bad.Detail = &proto.SilentDetail{Oldest: "no", Unproven: 1, SilentMin: 15}
	if err := f.e.Silent(t.Context(), teamOf(t, teamID), w.notices(t, worker, true), bad); err == nil {
		t.Fatal("a malformed detail was posted")
	}
}
