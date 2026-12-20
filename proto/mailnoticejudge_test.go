package proto

import "testing"

// Plan 00024 Task 1.6: readers of main take a mail notice only from the declared room seat (a code
// check, like an approval's), and take nothing else from that seat. The notice is for the
// coordinator, as a fact and never as text for a model; every other member ignores it.

func noticeEventContent(t *testing.T, kind string) string {
	t.Helper()
	content, err := MailNoticeContent(MailNotice{Event: noticeEvent, Kind: kind})
	if err != nil {
		t.Fatal(err)
	}
	return string(content.Compact())
}

func commsJudge(t *testing.T, self string) Judge {
	t.Helper()
	j := judge(t, self, PurposeMain)
	j.Roster = withComms(j.Roster)
	return j
}

func TestAMailNoticeFromTheRoomSeatIsAFactForTheCoordinatorAndIgnoredByEveryoneElse(t *testing.T) {
	raw := mustParse(t, event(roomSeatID, 0, noticeEventContent(t, MailApprovalNeeded)))
	v := commsJudge(t, coordID).Judge(raw)
	if v.Outcome != Fact || v.Content.Key != KeyMailNotice || v.Content.MailNotice != (MailNotice{Event: noticeEvent, Kind: MailApprovalNeeded}) {
		t.Fatalf("the coordinator's verdict of the room seat's notice: %+v", v)
	}
	for name, self := range map[string]string{"a worker": workerID, "the sender account": lxcWorkerID} {
		if v := commsJudge(t, self).Judge(raw); v.Outcome != Ignore {
			t.Errorf("%s was not told to ignore the notice: %+v", name, v)
		}
	}
}

func TestAMailNoticeFromAnyoneButTheRoomSeatIsDropped(t *testing.T) {
	for name, sender := range map[string]string{"a worker": workerID, "the coordinator": coordID, "the reader account": workerID, "the sender account": lxcWorkerID} {
		v := commsJudge(t, coordID).Judge(mustParse(t, event(sender, 0, noticeEventContent(t, MailNew))))
		if sender == coordID {
			// The coordinator is Self here: its own event is ignored as its own, which is no fact either.
			if v.Outcome == Fact {
				t.Errorf("%s: its own notice was taken as a fact: %+v", name, v)
			}
			continue
		}
		if v.Outcome != Drop || v.Reason != ReasonSender {
			t.Errorf("%s: a notice from a seat that is not the room seat: %+v, want a drop for the sender", name, v)
		}
	}
}

// The room seat reads text an outsider steers, so nothing it posts in main is taken but the notice:
// a text, a ping and a message of its own are dropped by the reader, whoever the reader is.
func TestTheRoomSeatsOtherPostsInMainAreDropped(t *testing.T) {
	for name, content := range map[string]string{
		"a text":   textContent([]string{coordID}, ""),
		"a ping":   pingContent("review", []string{coordID}, "", ""),
		"a notice": noticeContent(EventLeft, workerID, []string{coordID}),
	} {
		v := commsJudge(t, coordID).Judge(mustParse(t, event(roomSeatID, 0, content)))
		if v.Outcome != Drop || v.Reason != ReasonSender {
			t.Errorf("%s from the room seat: %+v, want a drop for the sender", name, v)
		}
	}
}
