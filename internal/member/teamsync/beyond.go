package teamsync

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"

	"github.com/LongTermSupport/lts-agentic-teamchat/matrix"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// beyondPageCap bounds the read of the room back to the oldest last named post, 100 events a
// page: a read that does not reach it is an error, never a shorter replay.
const beyondPageCap = 100

// beyond is the human posts the questions index only counts, found in the room (Plan 00002 Task
// 4.2, issue 154). A question names its oldest unanswered posts and counts the newer ones; but a
// post is answered by an agent's reply to it or to a later one, so while the last named post is
// unanswered no later post is answered, and every human post attached to the question after it
// is unanswered. after holds, for each event read, the questions it is newer than the last named
// post of; events are the events read that are newer than at least one such post, oldest first.
type beyond struct {
	events []json.RawMessage
	after  map[string]map[int64]bool
}

// readBeyond reads the room back from its head until it has met the last named post of every
// question that counts more unanswered posts than it names, and gives what it read newer than
// those. A read that fails, or that ends or reaches its cap before it has met them all, is an error:
// the replay of a promotion is whole or it fails.
func (s *sess) readBeyond(ctx context.Context, room string, idx *proto.QuestionIndex) (beyond, error) {
	out := beyond{after: map[string]map[int64]bool{}}
	lastOf := map[string]int64{}
	pending := map[int64]bool{}
	for _, b := range idx.UnansweredBeyond() {
		lastOf[b.Last] = b.N
		pending[b.N] = true
	}
	if len(pending) == 0 {
		return out, nil
	}
	var found []json.RawMessage
	_, err := matrix.ReadPages(ctx, s.c, room, matrix.MessagesRequest{Dir: matrix.Backward, Limit: pageSize}, beyondPageCap,
		func(page matrix.MessagesPage) (bool, error) {
			for _, raw := range page.Chunk {
				v, err := proto.Parse(raw)
				if err != nil {
					continue
				}
				id := str(v, "event_id")
				if n, isLast := lastOf[id]; isLast {
					delete(pending, n)
					if len(pending) == 0 {
						return true, nil
					}
					continue
				}
				if id != "" {
					found = append(found, raw)
					out.after[id] = maps.Clone(pending)
				}
			}
			return false, nil
		})
	if err != nil {
		return beyond{}, fmt.Errorf("read the unanswered posts past the questions index's names: %w", err)
	}
	if len(pending) > 0 {
		return beyond{}, fmt.Errorf("read the unanswered posts past the questions index's names: the room ends before the last named post of %d questions", len(pending))
	}
	slices.Reverse(found)
	out.events = found
	return out, nil
}

// wanted is whether verdict v of the event id, one of those readBeyond found, is a human post
// attached to a question it is newer than the last named post of.
func (b beyond) wanted(idx *proto.QuestionIndex, id string, v proto.Verdict) bool {
	return v.Class == proto.SenderHuman && b.after[id][idx.AttachmentOf(v.Human)]
}
