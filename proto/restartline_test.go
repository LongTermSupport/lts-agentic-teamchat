package proto

import "testing"

// Plan 00013 Task 2.3: a restart's receipt rides in the STATUS section as a line of its own form,
// and a restart request left unanswered is a `no receipt:` fact that says it is a restart.
func TestARestartReceiptRidesInTheStatusSection(t *testing.T) {
	rows := []ReceiptLine{
		{ID: qid('s'), To: envWorker, State: RestartDone, Restart: true},
		{ID: qid('t'), To: envWorker, State: RestartRefused, Reason: "rate-limited", Restart: true},
		{ID: qid('u'), To: envCoord, State: RestartAlreadyRunning, Restart: true},
	}
	got := mustRender(t, Delivery{Nonce: envNonce, Team: envTeam, Entries: []Entry{peerEntry()}, Receipts: rows})
	wantLines(t, "status", got[len(got)-4:],
		"== 3f9c2a71 STATUS, 3 receipts: your own sends' receipts, never messages; teamchat status '<id>' shows a send's receipts ==",
		"receipt: '"+qid('s')+"' to "+envWorker+": restart done",
		"receipt: '"+qid('t')+"' to "+envWorker+": restart refused (rate-limited)",
		"receipt: '"+qid('u')+"' to "+envCoord+": restart already-running",
	)
}

func TestARestartReceiptLineRefusals(t *testing.T) {
	cases := map[string]ReceiptLine{
		"a receipt state on a restart row": {ID: qid('s'), To: envWorker, State: ReceiptDelivered, Restart: true},
		"a restart outcome on a send row":  {ID: qid('s'), To: envWorker, State: RestartDone},
		"a refusal with no reason":         {ID: qid('s'), To: envWorker, State: RestartRefused, Restart: true},
		"a done with a reason":             {ID: qid('s'), To: envWorker, State: RestartDone, Reason: "x", Restart: true},
		"a reason that is prose":           {ID: qid('s'), To: envWorker, State: RestartRefused, Reason: "Not Kebab", Restart: true},
	}
	for name, row := range cases {
		_, err := Delivery{Nonce: envNonce, Team: envTeam, Entries: []Entry{humanEntry()}, Receipts: []ReceiptLine{row}}.Render()
		if slotOf(err) != "receipt" {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestAnUnansweredRestartIsANoReceiptFact(t *testing.T) {
	d := Delivery{Nonce: envNonce, Team: envTeam, NoReceipt: []NoReceipt{{ID: qid('s'), To: envWorker, Minutes: 6, Restart: true}}}
	got := mustRender(t, d)
	want := "no receipt: your restart request '" + qid('s') + "' for " + envWorker + " has had no receipt for 6 minutes; read it with teamchat status '" + qid('s') + "'"
	if got[len(got)-1] != want {
		t.Errorf("fact = %q, want %q", got[len(got)-1], want)
	}
}
