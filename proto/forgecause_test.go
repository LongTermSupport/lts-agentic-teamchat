package proto

import (
	"slices"
	"strings"
	"testing"
)

func TestForgeCauseSet(t *testing.T) {
	if got := strings.Join(ForgeCauses, " "); got != "not-found forge-down no-login" {
		t.Fatalf("ForgeCauses = %s", got)
	}
	want := map[string]string{
		CauseNotFound:  "not found or no access",
		CauseForgeDown: "forge unreachable",
		CauseNoLogin:   "no forge login",
	}
	for cause, text := range want {
		if got := ForgeCauseText(cause); got != text {
			t.Errorf("ForgeCauseText(%q) = %q, want %q", cause, got, text)
		}
	}
	if got := ForgeCauseText(""); got != "" {
		t.Errorf("ForgeCauseText(\"\") = %q, want none", got)
	}
}

func TestForgeHeldIsTransientAndNotFinal(t *testing.T) {
	cases := []struct {
		name string
		v    Verdict
		want bool
	}{
		{"unresolved down", Verdict{Outcome: Drop, Reason: ReasonUnresolved, Cause: CauseForgeDown}, true},
		{"unresolved no cause", Verdict{Outcome: Drop, Reason: ReasonUnresolved}, true},
		{"rate", Verdict{Outcome: Drop, Reason: ReasonForgeRate}, true},
		{"final not found", Verdict{Outcome: Drop, Reason: ReasonUnresolved, Cause: CauseNotFound, Final: true}, false},
		{"final no login", Verdict{Outcome: Drop, Reason: ReasonUnresolved, Cause: CauseNoLogin, Final: true}, false},
		{"provenance", Verdict{Outcome: Drop, Reason: ReasonProvenance}, false},
		{"delivered", Verdict{Outcome: Deliver}, false},
	}
	for _, c := range cases {
		if got := ForgeHeld(c.v); got != c.want {
			t.Errorf("%s: ForgeHeld = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestReceiptCauseIsAnOptionalFieldOfAnUnresolvedReason(t *testing.T) {
	for _, state := range []string{"held", "bounced"} {
		obj := receiptObj(`,"state":"` + state + `","reason":"unresolved","cause":"not-found","at":5`)
		c := mustDecode(t, MetaKeys, receiptContent(obj))
		if c.Receipt.Cause != CauseNotFound || c.Receipt.Reason != ReasonUnresolved {
			t.Errorf("%s: receipt = %+v", state, c.Receipt)
		}
	}
	// An older receipt, with no cause, still decodes.
	c := mustDecode(t, MetaKeys, receiptContent(receiptObj(`,"state":"held","reason":"unresolved","at":5`)))
	if c.Receipt.Cause != "" {
		t.Errorf("cause = %q, want none", c.Receipt.Cause)
	}
	refused := map[string]string{
		"cause outside the set":     `,"state":"held","reason":"unresolved","cause":"nope","at":1`,
		"cause on another reason":   `,"state":"held","reason":"rate","cause":"not-found","at":1`,
		"cause on delivered":        `,"state":"delivered","cause":"not-found","at":1`,
		"cause of the wrong kind":   `,"state":"held","reason":"unresolved","cause":3,"at":1`,
		"cause beside no reason":    `,"state":"recorded","cause":"forge-down","at":1`,
		"cause on a bounce reasons": `,"state":"bounced","reason":"stale","cause":"forge-down","at":1`,
	}
	for name, fields := range refused {
		if _, reason := decode(t, MetaKeys, receiptContent(receiptObj(fields))); reason != ReasonSchema {
			t.Errorf("%s: reason = %q, want schema", name, reason)
		}
	}
}

func TestReceiptContentCarriesTheCause(t *testing.T) {
	r := Receipt{Of: pingEvent, To: []string{workerID}, State: ReceiptHeld, Reason: ReasonUnresolved, Cause: CauseForgeDown, At: 9}
	content, err := ReceiptContent(r)
	if err != nil {
		t.Fatal(err)
	}
	text := string(content.Compact())
	if !strings.Contains(text, `"cause":"forge-down"`) || !strings.Contains(text, "receipt: held (unresolved, forge-down)") {
		t.Fatalf("content = %s", text)
	}
	back := mustDecode(t, MetaKeys, text)
	if back.Receipt.Cause != CauseForgeDown {
		t.Errorf("round trip cause = %q", back.Receipt.Cause)
	}
	r.Cause = "nope"
	if _, err := ReceiptContent(r); err == nil {
		t.Error("a cause outside the set was written")
	}
	// A receipt without a cause is byte-identical to what an older kit wrote.
	r.Cause = ""
	plain, err := ReceiptContent(r)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(plain.Compact()), "cause") {
		t.Errorf("a receipt with no cause names one: %s", plain.Compact())
	}
}

func TestReceiptTxnKeepsItsOldFormWithNoCause(t *testing.T) {
	old := ReceiptTxn(pingEvent, workerID, ReceiptHeld, ReasonUnresolved)
	if got := ReceiptTxnCause(pingEvent, workerID, ReceiptHeld, ReasonUnresolved, ""); got != old {
		t.Errorf("no cause changed the transaction: %s != %s", got, old)
	}
	seen := []string{old}
	for _, c := range ForgeCauses {
		got := ReceiptTxnCause(pingEvent, workerID, ReceiptHeld, ReasonUnresolved, c)
		if slices.Contains(seen, got) {
			t.Errorf("cause %q repeats a transaction", c)
		}
		seen = append(seen, got)
	}
}

func TestReceiptLineNamesTheCause(t *testing.T) {
	row := ReceiptLine{ID: pingEvent, To: "myrepo.2+desk.podman", State: ReceiptHeld, Reason: ReasonUnresolved, Cause: CauseNotFound}
	line, ok := row.line()
	if !ok || !strings.HasSuffix(line, ": held (unresolved, not found or no access)") {
		t.Fatalf("line = %q, %v", line, ok)
	}
	row.Cause = "nope"
	if _, ok := row.line(); ok {
		t.Error("a cause outside the set rendered")
	}
	row.Cause, row.Reason = CauseNotFound, ReasonRate
	if _, ok := row.line(); ok {
		t.Error("a cause on another reason rendered")
	}
}
