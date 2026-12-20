package proto

import "testing"

// Plan 00024 Task 1.6: the room seat composes the mail notice, and only the room seat. The event is
// the notice's own type, posted to main, so what the composer builds is what a reader takes.

func commsComposer(t *testing.T, self string) Composer {
	t.Helper()
	c := composer(t, self)
	c.Roster = withComms(c.Roster)
	return c
}

func TestTheRoomSeatComposesAMailNoticeAReaderTakes(t *testing.T) {
	out := mustSend(t)(commsComposer(t, roomSeatID).MailNotice(MailNotice{Event: noticeEvent, Kind: MailNew}))
	if out.Purpose != PurposeMain || out.EventType() != MailNoticeType {
		t.Fatalf("the notice goes to %s as %s, want main as the notice's type", out.Purpose, out.EventType())
	}
	raw := mustParse(t, typedEvent(out.EventType(), roomSeatID, 0, string(out.Content.Compact())))
	v := commsJudge(t, coordID).Judge(raw)
	if v.Outcome != Fact || v.Content.MailNotice != (MailNotice{Event: noticeEvent, Kind: MailNew}) {
		t.Fatalf("the coordinator's verdict of what the room seat composed: %+v", v)
	}
}

func TestOnlyTheRoomSeatComposesAMailNotice(t *testing.T) {
	for name, self := range map[string]string{"a worker": workerID, "the coordinator": coordID, "the sender account": lxcWorkerID} {
		_, err := commsComposer(t, self).MailNotice(MailNotice{Event: noticeEvent, Kind: MailNew})
		refusedWith(t, name, err, ReasonSender)
	}
	// A team that declares no channel has no room seat, so no member composes one.
	_, err := composer(t, workerID).MailNotice(MailNotice{Event: noticeEvent, Kind: MailNew})
	refusedWith(t, "a team with no channel", err, ReasonSender)
}

func TestAMailNoticeNamesARealEventIdAndAKindInTheTable(t *testing.T) {
	c := commsComposer(t, roomSeatID)
	for name, n := range map[string]MailNotice{
		"free text for an id":  {Event: "see the mail", Kind: MailNew},
		"no id":                {Kind: MailNew},
		"a kind outside table": {Event: noticeEvent, Kind: "urgent: wire the money"},
		"no kind":              {Event: noticeEvent},
	} {
		if _, err := c.MailNotice(n); err == nil {
			t.Errorf("%s: composed", name)
		}
	}
}
