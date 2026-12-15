package proto

import "testing"

// tokensAnswerEvent is a seat's teamchat.tokens answer to the root ping, from sender, ageMs old.
func tokensAnswerEvent(sender string, ageMs int64, root string) string {
	return event(sender, ageMs, `{"msgtype":"m.notice","body":"token usage answer","m.relates_to":`+answerRel(root)+`,"teamchat.tokens":`+tokensGood+`}`)
}

// tokensLookup is testLookup plus the coordinator's own tokens ping to the worker.
func tokensLookup(self string) fakeLookup {
	l := testLookup(self)
	l.pings = map[string]OwnPing{
		pingEvent:   {Verb: VerbTokens, To: []string{workerID}, OriginTs: testNow - 60_000},
		otherEvent:  {Verb: "review", To: []string{workerID}, OriginTs: testNow - 60_000},
		selfEvent:   {Verb: VerbTokens, To: []string{workerID}, OriginTs: testNow - 3_600_000},
		checkEvent:  {Verb: VerbTokens, To: []string{lxcWorkerID}, OriginTs: testNow - 60_000},
		judgedEvent: {Verb: VerbTokens, To: []string{workerID}, OriginTs: testNow - 60_000},
	}
	return l
}

func judgeTokens(t *testing.T, self string) Judge {
	t.Helper()
	j := judge(t, self, PurposeMain)
	j.Lookup = tokensLookup(self)
	return j
}

func TestTokensAnswerIsRecordedAndTracked(t *testing.T) {
	v := judgeTokens(t, coordID).Judge(mustParse(t, tokensAnswerEvent(workerID, 0, pingEvent)))
	if v.Outcome != Record || v.Reason != "" {
		t.Fatalf("a tokens answer is recorded, not shown to the session: %+v", v)
	}
	if v.Answer == nil || v.Answer.Ping != pingEvent || v.Answer.Verb != VerbDone || !v.Answer.OnTime {
		t.Fatalf("the answer is tracked as the ping's answer, on time: %+v", v.Answer)
	}
	if v.Content.Key != KeyTokens || len(v.Content.Tokens.Windows) != 2 {
		t.Fatalf("the verdict carries the decoded answer: %+v", v.Content)
	}
}

func TestTokensAnswerPastTheDeadlineIsLateButStillTracked(t *testing.T) {
	v := judgeTokens(t, coordID).Judge(mustParse(t, tokensAnswerEvent(workerID, 0, selfEvent)))
	if v.Outcome != Record || v.Answer == nil || v.Answer.OnTime {
		t.Fatalf("an answer to an hour-old ping is tracked late: %+v", v)
	}
}

func TestTokensAnswerRefusals(t *testing.T) {
	cases := map[string]struct {
		self, sender, root string
		outcome            Outcome
		reason             string
	}{
		"not the addressee of the ping": {coordID, workerID, checkEvent, Ignore, IgnoreNotAddressed},
		"a ping that is not tokens":     {coordID, workerID, otherEvent, Ignore, IgnoreNotAddressed},
		"no own ping at all":            {coordID, workerID, "$" + "z" + judgedEvent[2:], Ignore, IgnoreNotAddressed},
		"a worker that sent no ping":    {workerID, coordID, pingEvent, Ignore, IgnoreNotAddressed},
		"an unrostered sender":          {coordID, "@stranger:" + testServer, pingEvent, Drop, ReasonSender},
	}
	for name, c := range cases {
		v := judgeTokens(t, c.self).Judge(mustParse(t, tokensAnswerEvent(c.sender, 0, c.root)))
		if v.Outcome != c.outcome || v.Answer != nil || (c.reason != "" && v.Reason != c.reason) {
			t.Errorf("%s: %+v", name, v)
		}
	}
}

func TestTokensAnswerNeedsTheAnswerForm(t *testing.T) {
	loose := event(workerID, 0, `{"msgtype":"m.notice","body":"x","teamchat.tokens":`+tokensGood+`}`)
	if v := judgeTokens(t, coordID).Judge(mustParse(t, loose)); v.Outcome != Drop || v.Reason != ReasonSchema {
		t.Fatalf("%+v", v)
	}
}
