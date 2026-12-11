package proto

import "testing"

// liaisonJudge is the questions room's judge as the liaison (the worker's seat of the test
// roster) stands to it.
func liaisonJudge(t *testing.T) Judge {
	t.Helper()
	j := judge(t, workerID, PurposeQuestions)
	j.Roster = withLiaison(j.Roster)
	return j
}

// Plan 00004 Phase 6: the liaison reads the questions room and delivers nothing from it. A human
// post is judged as the coordinator judges it and kept with its decoded body, so the read-only
// fold attaches it to its question; the verdict is an ignore, never a delivery.
func TestTheLiaisonFoldsAHumanPostAndDeliversNothing(t *testing.T) {
	v := liaisonJudge(t).Judge(mustParse(t, event(aliceID, 0, humanContent(""))))
	if v.Outcome != Ignore || v.Reason != IgnoreNotCoordinator || v.Kind != "" {
		t.Fatalf("verdict %v %q %q, want an ignore for the coordinator's delivery", v.Outcome, v.Reason, v.Kind)
	}
	if v.Class != SenderHuman || v.Human.Body == "" {
		t.Fatalf("verdict class %v human %+v: the post is not kept for the fold", v.Class, v.Human)
	}
}

// A human post the coordinator would drop or refuse is an ignore with nothing kept for the liaison:
// it folds no body, and it is never counted as a drop of the liaison's.
func TestTheLiaisonKeepsNoBodyOfAPostTheCoordinatorWouldDrop(t *testing.T) {
	for name, content := range map[string]string{
		"carried": humanContent(humanCarried),
		"empty":   `{"msgtype":"m.text","body":""}`,
	} {
		v := liaisonJudge(t).Judge(mustParse(t, event(aliceID, 0, content)))
		if v.Outcome != Ignore || v.Reason != IgnoreNotCoordinator || v.Human.Body != "" {
			t.Errorf("%s: verdict %v %q human %+v, want a bare ignore", name, v.Outcome, v.Reason, v.Human)
		}
	}
}

// What the liaison does not read stays as it was for a seat that is not the coordinator: an agent's
// text is ignored, and an agent's question still feeds the index.
func TestTheLiaisonStillIgnoresAgentTextAndIndexesQuestions(t *testing.T) {
	j := liaisonJudge(t)
	if v := j.Judge(mustParse(t, event(coordID, 0, textContent([]string{workerID}, "")))); v.Outcome != Ignore || v.Reason != IgnoreNotCoordinator {
		t.Errorf("agent text: verdict %v %q", v.Outcome, v.Reason)
	}
	question := `{"msgtype":"m.text","body":"Q1 Which?","teamchat.question":{"v":1,"n":1}}`
	if v := j.Judge(mustParse(t, event(coordID, 0, question))); v.Outcome != Index {
		t.Errorf("a question: verdict %v %q, want index", v.Outcome, v.Reason)
	}
}
