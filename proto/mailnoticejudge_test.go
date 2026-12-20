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

// noticePost is a mail notice of this kind posted by sender.
func noticePost(t *testing.T, sender, kind string) string {
	t.Helper()
	return event(sender, 0, noticeEventContent(t, kind))
}

func commsJudge(t *testing.T, self string) Judge {
	t.Helper()
	j := judge(t, self, PurposeMain)
	j.Roster = withComms(j.Roster)
	return j
}

func TestAMailNoticeFromTheRoomSeatIsAFactForTheCoordinatorAndIgnoredByEveryoneElse(t *testing.T) {
	raw := mustParse(t, noticePost(t, roomSeatID, MailApprovalNeeded))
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

// One notice per mail-in event: the room seat cannot flood main by noticing the same mail again. A
// repeat for an event already noticed is ignored as seen, whatever its kind, and a notice for another
// event is taken.
func TestASecondMailNoticeForTheSameMailInEventIsIgnored(t *testing.T) {
	j := commsJudge(t, coordID)
	j.Notices = &NoticeSet{}
	first := mustParse(t, noticePost(t, roomSeatID, MailNew))
	if v := j.Judge(first); v.Outcome != Fact {
		t.Fatalf("the first notice: %+v", v)
	}
	again := mustParse(t, noticePost(t, roomSeatID, MailApprovalNeeded))
	if v := j.Judge(again); v.Outcome != Ignore || v.Reason != IgnoreSeen {
		t.Errorf("a second notice for the same mail: %+v, want an ignore as seen", v)
	}
	other, err := MailNoticeContent(MailNotice{Event: otherNoticeEvent, Kind: MailNew})
	if err != nil {
		t.Fatal(err)
	}
	if v := j.Judge(mustParse(t, event(roomSeatID, 0, string(other.Compact())))); v.Outcome != Fact {
		t.Errorf("a notice for another mail was not taken: %+v", v)
	}
}

const otherNoticeEvent = "$otherMailEventId0123456789abcdefghijklmnopq"

func TestAMailNoticeThatIsNotTakenIsNotRemembered(t *testing.T) {
	// A worker's notice is dropped, so it uses up nothing: the room seat's for the same mail is taken.
	j := commsJudge(t, coordID)
	j.Notices = &NoticeSet{}
	if v := j.Judge(mustParse(t, noticePost(t, workerID, MailNew))); v.Outcome != Drop {
		t.Fatalf("a worker's notice: %+v", v)
	}
	if v := j.Judge(mustParse(t, noticePost(t, roomSeatID, MailNew))); v.Outcome != Fact {
		t.Errorf("the seat's notice after a worker's for the same mail: %+v", v)
	}
}

// The notice is a message, and the homeserver does not limit what the room seat posts in main, so a
// reader holds the whole line: whatever else the seat posts in main, a free text, a ping, a notice of
// the admin's kind or nothing, is dropped for its sender and never read as the text it carries, and a
// notice in any other room is no notice there.
func TestAnythingTheRoomSeatPostsInMainButANoticeIsDropped(t *testing.T) {
	j := commsJudge(t, coordID)
	for name, content := range map[string]string{
		"a text":   textContent([]string{coordID}, ""),
		"a ping":   pingContent("review", []string{coordID}, "", ""),
		"nothing":  `{}`,
		"a notice": noticeContent(EventLeft, workerID, []string{coordID}),
		"a human":  humanContent(mention(coordID)),
	} {
		if v := j.Judge(mustParse(t, event(roomSeatID, 0, content))); v.Outcome != Drop {
			t.Errorf("the room seat's post of %s in main: %+v, want a drop", name, v)
		}
	}
	for _, purpose := range []string{PurposeQuestions, PurposeMeta, PurposeReports} {
		other := judge(t, coordID, purpose)
		other.Roster = withComms(other.Roster)
		if v := other.Judge(mustParse(t, noticePost(t, roomSeatID, MailNew))); v.Outcome == Fact || v.Outcome == Deliver {
			t.Errorf("a notice in %s was taken: %+v", purpose, v)
		}
	}
}

// The room seat posts in main and need not read it: whatever is posted there, however it is shaped,
// is judged as nothing for the seat, so the team's traffic never reaches a model that also reads
// attacker-steered mail.
func TestNothingInMainIsDeliveredToTheRoomSeat(t *testing.T) {
	seat := commsJudge(t, roomSeatID)
	for name, ev := range map[string]string{
		"a text addressed to it":        event(coordID, 0, textContent([]string{roomSeatID}, "")),
		"a ping addressed to it":        event(coordID, 0, pingContent("review", []string{roomSeatID}, "", "")),
		"an admin notice":               event(adminID, 0, noticeContent(EventLeft, workerID, []string{roomSeatID})),
		"a human mentioning it":         event(aliceID, 0, humanContent(mention(roomSeatID))),
	} {
		if v := seat.Judge(mustParse(t, ev)); v.Outcome != Ignore {
			t.Errorf("%s: the room seat's verdict is %+v, want an ignore", name, v)
		}
	}
	// The same events reach another member as before: only the seat's reading is narrowed.
	other := commsJudge(t, coordID)
	if v := other.Judge(mustParse(t, event(workerID, 0, textContent([]string{coordID}, "")))); v.Outcome != Deliver {
		t.Errorf("a text addressed to the coordinator is no longer delivered: %+v", v)
	}
	// A mail account reads its one room and no main (IsMailKind): the reader account is the worker
	// the roster declares, so the same traffic is nothing to it.
	reader := commsJudge(t, workerID)
	if v := reader.Judge(mustParse(t, event(coordID, 0, textContent([]string{workerID}, "")))); v.Outcome != Ignore {
		t.Errorf("a text addressed to the reader account in main: %+v, want an ignore", v)
	}
}

func TestAMailNoticeFromAnyoneButTheRoomSeatIsDropped(t *testing.T) {
	for name, sender := range map[string]string{"a worker": workerID, "the coordinator": coordID, "the reader account": workerID, "the sender account": lxcWorkerID} {
		v := commsJudge(t, coordID).Judge(mustParse(t, noticePost(t, sender, MailNew)))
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
