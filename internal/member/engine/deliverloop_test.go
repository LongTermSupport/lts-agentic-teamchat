package engine

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/exits"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/fakeinbox"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/inbox"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/records"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// imageResult is what an image delivery gave: the user frame's text, what the fake team's Media was
// asked last, and how many times.
type imageResult struct {
	content string
	asked   mediaAsk
	calls   int
}

// imageDelivery delivers the human's post 1 of a team, its image flag image, over the fake inbox,
// the fake team's Media answering path and err.
func imageDelivery(t *testing.T, image bool, path string, err error) imageResult {
	t.Helper()
	dw := &dworld{}
	dw.world = newWorldWith(t, state.DeliverySocket, func(c *Config) {
		c.Inbox = inbox.NewDialer(c.Clock)
	}, func(*Engine) {})
	dw.transcript = filepath.Join(t.TempDir(), "session.jsonl")
	check(t, os.WriteFile(dw.transcript, nil, 0o600))
	sock := filepath.Join(t.TempDir(), "1.sock")
	ib, serr := fakeinbox.Start(sock, fakeinbox.Options{Token: testToken, Clock: dw.clk})
	check(t, serr)
	t.Cleanup(func() { check(t, ib.Close()) })
	a := tid(t, "alpha")
	f := dw.held(a)
	f.notices.set(roster(a))
	f.mu.Lock()
	f.media, f.mediaErr = records.Media{Team: a, ID: evID(1), Path: path}, err
	f.mu.Unlock()
	it := humanItem(a, 1, startWall, "media: image; type: image/png; size: 12 bytes; file: a.png")
	it.Verdict.Human.Image = image
	dw.persist(a, it)
	check(t, dw.e.SetSession(t.Context(), SessionFacts{Socket: sock, Token: testToken, Transcript: dw.transcript}))
	check(t, ib.Await(t.Context(), 2))
	f.mu.Lock()
	defer f.mu.Unlock()
	return imageResult{content: ib.Frames()[1].Content, asked: f.mediaAsked, calls: f.mediaCalls}
}

// Issue 151: a human's image post is fetched for the session before its delivery is built, and the
// entry carries the file's path, so the session can view it.
func TestDeliveryOfAnImageCarriesItsPath(t *testing.T) {
	got := imageDelivery(t, true, "/seat/media/abc.png", nil)
	if !strings.Contains(got.content, "\nimage: /seat/media/abc.png (fetched for you: read that file to view the image)\n") {
		t.Errorf("the delivery has no image line:\n%s", got.content)
	}
	if got.calls != 1 || got.asked.id != evID(1) || got.asked.out != nil {
		t.Errorf("Media was asked %+v %d times", got.asked, got.calls)
	}
}

// A refused image is told by its reason in the entry, never dropped, and the post still arrives.
func TestDeliveryOfARefusedImageSaysWhy(t *testing.T) {
	a := tid(t, "alpha")
	for name, tc := range map[string]struct {
		err  error
		want string
	}{
		"too big":   {exits.New(exits.CodeSize, &a, "too big"), proto.ImageTooBig},
		"not image": {exits.New(exits.CodeSchema, &a, "not an image"), proto.ImageNotImage},
		"gone":      {exits.New(exits.CodeNotFound, &a, "gone"), proto.ImageGone},
		"other":     {errors.New("connection reset"), proto.ImageFailed},
	} {
		t.Run(name, func(t *testing.T) {
			got := imageDelivery(t, true, "", tc.err)
			if !strings.Contains(got.content, "\nimage: not fetched ("+tc.want+"); teamchat media '"+evID(1)+"' says more\n") ||
				!strings.Contains(got.content, "media: image; type: image/png") {
				t.Errorf("%s: the delivery is:\n%s", name, got.content)
			}
		})
	}
}

// A post that is not an image asks nothing of the media API.
func TestDeliveryOfAPostThatIsNotAnImageFetchesNothing(t *testing.T) {
	got := imageDelivery(t, false, "/seat/media/abc.png", nil)
	if got.calls != 0 || strings.Contains(got.content, "\nimage:") {
		t.Errorf("Media was asked %d times; the delivery is:\n%s", got.calls, got.content)
	}
}

// DV1 end to end over the real dialer and fakeinbox: the auth line, then the user line carrying
// the delivery, written yes. The inbox never answers the auth line, so a wrong token is not seen
// by the link: the session refuses it, takes no user line, and only the transcript's proof
// (n3e-9) can find that delivery missing; the token is never in link.log.
func TestDeliveryOverTheInboxSocket(t *testing.T) {
	dw := &dworld{dial: newFakeDialer()}
	dw.world = newWorldWith(t, state.DeliverySocket, func(c *Config) {
		c.Inbox = inbox.NewDialer(c.Clock)
	}, func(*Engine) {})
	dw.transcript = filepath.Join(t.TempDir(), "session.jsonl")
	check(t, os.WriteFile(dw.transcript, nil, 0o600))
	// t.TempDir is short enough for a unix socket path (107 bytes).
	path := filepath.Join(t.TempDir(), "1.sock")
	ib, err := fakeinbox.Start(path, fakeinbox.Options{Token: testToken, Clock: dw.clk})
	check(t, err)
	t.Cleanup(func() { check(t, ib.Close()) })
	a := tid(t, "alpha")
	dw.live(a)
	dw.persist(a, humanItem(a, 1, startWall, "hello"))
	check(t, dw.e.SetSession(t.Context(), SessionFacts{Socket: path, Token: testToken, Transcript: dw.transcript}))
	check(t, ib.Await(t.Context(), 2))
	frames := ib.Frames()
	if auth := frames[0]; !auth.Auth || !auth.Accepted || auth.Content != "" {
		t.Fatalf("the auth frame: %+v", auth)
	}
	if user := frames[1]; user.Auth || !user.Accepted || !strings.Contains(user.Content, "1 message on alpha") || !strings.Contains(user.Content, evID(1)) {
		t.Fatalf("the user frame: %+v", user)
	}
	dw.until(func() bool {
		s := dw.e.teams[a].store
		return len(s.Awaiting) == 1 && s.Awaiting[0].Written == state.WrittenYes
	})
	const wrong = "wrong-token-0123"
	check(t, dw.e.SetSession(t.Context(), SessionFacts{Token: wrong}))
	dw.persist(a, humanItem(a, 2, startWall+1, "two"))
	dw.advance(paceWait)
	check(t, ib.Await(t.Context(), 3))
	if refused := ib.Frames()[2]; !refused.Auth || refused.Accepted || refused.Reason != "auth" {
		t.Fatalf("a wrong token's frame: %+v", refused)
	}
	if log := dw.log.String(); strings.Contains(log, testToken) || strings.Contains(log, wrong) {
		t.Fatal("link.log carries the inbox token")
	}
}
