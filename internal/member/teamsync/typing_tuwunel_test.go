//go:build tuwunel

package teamsync

// Plan 00008 Task 0.1 on a real Tuwunel: a human's typing notification reaches a member's own
// sync, under the member filter of the D2 decision, as an m.typing ephemeral event of the main
// room, and the flag ends on its timeout. `go test -tags tuwunel` with FAKEHS_TUWUNEL_BIN.

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-go-kit/clock"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/testwait"
	"github.com/LongTermSupport/lts-agentic-teamchat/matrix"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

const (
	// typingTimeoutMS is the shortest typing timeout asked for; the server may raise it.
	typingTimeoutMS = 1000
	// typingAppears bounds the wait for the notification to reach the member's sync.
	typingAppears = 20 * time.Second
	// typingEnds bounds the wait for the flag to end on its own: a server may clamp the timeout
	// up to a floor of tens of seconds.
	typingEnds = 90 * time.Second
	typingPoll = 2 * time.Second
)

// putTyping is PUT /rooms/{room}/typing/{user}: the user's own typing flag, set with a timeout.
func (w *world) putTyping(ctx context.Context, local string) {
	w.t.Helper()
	path := fmt.Sprintf("%s/_matrix/client/v3/rooms/%s/typing/%s", w.base, url.PathEscape(w.main), url.PathEscape(user(local)))
	body := fmt.Sprintf(`{"typing":true,"timeout":%d}`, typingTimeoutMS)
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, path, bytes.NewBufferString(body))
	check(w.t, err)
	req.Header.Set("Authorization", "Bearer "+w.tokens[local])
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	check(w.t, err)
	if err := resp.Body.Close(); err != nil {
		w.t.Fatalf("close typing answer: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		w.t.Fatalf("typing PUT status %d", resp.StatusCode)
	}
}

// mainTyping polls the member's sync until main's update says whether alice types (want), and
// returns how long that took. A sync answer with no m.typing says nothing and is polled past.
func (w *world) mainTyping(ctx context.Context, c *matrix.Client, filter []byte, since *string, want bool, limit time.Duration) (time.Duration, bool) {
	w.t.Helper()
	clk := clock.System()
	start := clk.Mono()
	for clk.Mono()-start < limit {
		resp, err := c.Sync(ctx, matrix.SyncRequest{Since: *since, Timeout: typingPoll, FilterJSON: filter})
		check(w.t, err)
		*since = resp.NextBatch
		for id, up := range resp.Join {
			if id != w.main {
				w.t.Errorf("a room besides main in the answer: the filter names one room")
			}
			if up.TypingKnown && slices.Contains(up.Typing, user(alice)) == want {
				return clk.Mono() - start, true
			}
		}
	}
	return clk.Mono() - start, false
}

func TestTuwunelTypingReachesAMemberSyncUnderTheNarrowFilter(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), testwait.Budget)
	defer cancel()
	w := tuwunelWorld(t)
	c := w.client(me)
	filter := proto.SyncFilter(w.roster, proto.Anchors{Server: server, Team: teamName, MainRoom: w.main, Self: user(me)}, false).Compact()
	first, err := c.Sync(ctx, matrix.SyncRequest{FilterJSON: filter})
	check(t, err)
	since := first.NextBatch

	w.putTyping(ctx, alice)
	took, ok := w.mainTyping(ctx, c, filter, &since, true, typingAppears)
	if !ok {
		t.Fatalf("no m.typing naming the typist reached the member's sync in %s under the D2 filter", typingAppears)
	}
	t.Logf("typing reached the member's sync after %s", took)

	took, ok = w.mainTyping(ctx, c, filter, &since, false, typingEnds)
	if !ok {
		t.Fatalf("the typing flag did not end within %s of a %d ms timeout", typingEnds, typingTimeoutMS)
	}
	t.Logf("typing ended on its timeout after %s (asked %d ms)", took, typingTimeoutMS)
}
