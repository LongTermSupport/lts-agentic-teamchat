package state

import (
	"errors"
	"strings"
	"testing"
)

const holdsDoc = `{"v":1,"held":[{"kind":"signal","id":"00000000000000a1","why":"untold"},{"kind":"membership","id":"00000000000000b2","why":"untimed"}]}`

// Plan 00012 Task 2.7: holds.json is the signals and notices the session was never told, by their
// identity and a closed reason, never their text.
func TestDecodeHolds(t *testing.T) {
	empty := `{"v":1,"held":[]}`
	accepts(t, DecodeHolds, holdsDoc, empty)
	h, err := DecodeHolds([]byte(holdsDoc))
	if err != nil || len(h.Held) != 2 || h.Held[0].Kind != HoldSignal || h.Held[1].Why != WhyUntimed {
		t.Fatalf("DecodeHolds = %+v, %v", h, err)
	}
	strictRefusals(t, holdsFile, holdsDoc, "held", MaxHolds, DecodeHolds)
	refusesAll(t, holdsFile, holdsDoc, DecodeHolds, []refusal{
		{`"signal"`, `"SECRET"`, CodeSchema},
		{`"00000000000000a1"`, `"SECRET"`, CodeSchema},
		{`"untold"`, `"SECRET"`, CodeSchema},
		{`"kind":"membership","id":"00000000000000b2"`, `"kind":"signal","id":"00000000000000a1"`, CodeSchema},
	})
}

func TestHoldsKeepAndRelease(t *testing.T) {
	var h Holds
	if err := h.Keep(HoldSignal, "00000000000000a1", WhyUntold); err != nil {
		t.Fatal(err)
	}
	if err := h.Keep(HoldSignal, "00000000000000a1", WhyUntimed); err != nil || len(h.Held) != 1 || h.Held[0].Why != WhyUntimed {
		t.Fatalf("the same identity kept again: %+v, %v", h, err)
	}
	if err := h.Keep(HoldMembership, "00000000000000b2", WhyUntold); err != nil {
		t.Fatal(err)
	}
	if !h.Release(HoldSignal) || len(h.Held) != 1 || h.Held[0].Kind != HoldMembership {
		t.Fatalf("release of signals: %+v", h)
	}
	if h.Release(HoldSignal) {
		t.Fatal("a release of nothing reported a change")
	}
}

// The list is closed: past its cap a hold is refused with the closed ErrHoldsFull, never grown.
func TestHoldsAreBounded(t *testing.T) {
	var h Holds
	for i := range capHolds {
		if err := h.Keep(HoldSignal, signalIDOf(i), WhyUntold); err != nil {
			t.Fatalf("hold %d: %v", i, err)
		}
	}
	err := h.Keep(HoldSignal, signalIDOf(capHolds), WhyUntold)
	if !errors.Is(err, ErrHoldsFull) || len(h.Held) != capHolds {
		t.Fatalf("past the cap: %v, %d held", err, len(h.Held))
	}
	data, encErr := h.Encode()
	if encErr != nil || len(data) > MaxHolds {
		t.Fatalf("the full list is %d bytes (cap %d): %v", len(data), MaxHolds, encErr)
	}
	w := newWorld(t)
	full := w.run.Dir() + "/holds.json"
	check(t, Write(w.root, full, h))
	back, err := Read(w.root, full, MaxHolds, DecodeHolds)
	check(t, err)
	if len(back.Held) != capHolds {
		t.Fatalf("read back %d holds", len(back.Held))
	}
	if _, err := DecodeHolds([]byte(strings.Replace(holdsDoc, `"held":[`, `"held":[`+strings.Repeat(`{"kind":"signal","id":"00000000000000a1","why":"untold"},`, capHolds), 1))); err == nil {
		t.Fatal("a list over its cap was read")
	}
}

func signalIDOf(i int) string {
	const digits = "0123456789abcdef"
	return "00000000000000" + string(digits[i/16]) + string(digits[i%16])
}
