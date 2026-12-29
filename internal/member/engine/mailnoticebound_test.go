package engine

import (
	"encoding/json"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/exits"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// stamped is event with its server time set to ms.
func stamped(t *testing.T, event json.RawMessage, ms int64) json.RawMessage {
	t.Helper()
	var fields map[string]any
	if err := json.Unmarshal(event, &fields); err != nil {
		t.Fatal(err)
	}
	fields["origin_server_ts"] = ms
	raw, err := json.Marshal(fields)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// noticePages are count pages of the seat's own notices for other mail, each posted at ms.
func noticePages(t *testing.T, sender string, count int, ms int64) [][]json.RawMessage {
	t.Helper()
	pages := make([][]json.RawMessage, 0, count)
	for p := range count {
		page := make([]json.RawMessage, 0, 100)
		for i := range 100 {
			n := 1000 + p*100 + i
			page = append(page, stamped(t, ownNoticeEvent(t, evID(n), sender, evID(n+5000)), ms))
		}
		pages = append(pages, page)
	}
	return pages
}

// Plan 00024 Task 1.6: the notice's check reads main no further back than the mail it is for, and
// every notice since then, however many there are.
func TestAMailNoticeIsCheckedAgainstEveryNoticeSinceItsMail(t *testing.T) {
	id := tid(t, "alpha")
	seat, reader := agent(id, 1), agent(id, 4)
	const mailMS, long = 100_000_000, 2 * recoverySkewMS
	mail := stamped(t, mailInEvent(evID(70), reader), mailMS)
	before := []json.RawMessage{stamped(t, ownNoticeEvent(t, evID(71), seat, evID(72)), mailMS-long)}
	// The notice of this mail is stamped a little before it: the server's clock stepped back.
	earlier := []json.RawMessage{stamped(t, ownNoticeEvent(t, evID(73), seat, evID(70)), mailMS-1000)}
	for name, tc := range map[string]struct {
		code  string
		main  [][]json.RawMessage
		reads int
	}{
		"many notices since the mail": {
			main: append(noticePages(t, seat, 6, mailMS+1000), before), reads: 7,
		},
		"its own notice far back": {
			code: exits.CodeDuplicate, main: append(noticePages(t, seat, 6, mailMS+1000), earlier), reads: 7,
		},
		"a fresh mail": {
			main: [][]json.RawMessage{before, noticePages(t, seat, 1, mailMS-long)[0]}, reads: 1,
		},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t, state.DeliverySocket)
			f := w.noticeSeat(id, seat)
			f.notices.pages = map[string][]json.RawMessage{noticeMailIn: {mail}}
			f.notices.paged = map[string][][]json.RawMessage{mainRoom: tc.main}
			a := w.mailNotice(evID(70), proto.MailNew)
			if tc.code == "" {
				posted(t, a)
			} else if a.d.Error == nil || a.d.Error.Code != tc.code {
				t.Fatalf("the answer %+v, want a refusal of code %s", a.d.Error, tc.code)
			}
			f.notices.mu.Lock()
			reads := f.notices.reads[mainRoom]
			f.notices.mu.Unlock()
			if reads != tc.reads {
				t.Errorf("main was read %d pages, want %d", reads, tc.reads)
			}
		})
	}
}
