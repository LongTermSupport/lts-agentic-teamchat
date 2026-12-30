package engine

import (
	"encoding/json"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/exits"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/team"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// Plan 00024 Task 1.6: a notice still waiting to be posted counts as given, so a seat that repeats
// itself while the server is away queues one notice for a mail and no more.
func TestARepeatOfAQueuedMailNoticeIsRefused(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	id := tid(t, "alpha")
	f := w.noticeSeat(id, agent(id, 1))
	f.notices.pages = map[string][]json.RawMessage{noticeMailIn: {mailInEvent(evID(70), agent(id, 4))}}
	w.e.SetHealth(id, team.Health{Down: true, Verified: true})
	if first := w.mailNotice(evID(70), proto.MailNew); !sentOf(t, first).Queued {
		t.Fatalf("the first notice was not queued: %+v", first.d)
	}
	second := w.mailNotice(evID(70), proto.MailRefused)
	if second.d.Error == nil || second.d.Error.Code != exits.CodeDuplicate {
		t.Fatalf("the repeat: %+v", second.d.Error)
	}
}
