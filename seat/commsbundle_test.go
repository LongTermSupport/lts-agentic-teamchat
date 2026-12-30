package seat

import (
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// Plan 00024 Task 1.12: a mail account is in one room and cannot read main, so its bundle names that
// room in main_room and says which kind it is in comms_kind. The key is there only for such an
// account; an ordinary seat's bundle is unchanged. A reader that does not know the key refuses the
// bundle for its unknown key, so an old build fails closed and never takes a mail room for main.
func TestACommsBundleCarriesItsKindAndAnOrdinaryOneHasNoSuchKey(t *testing.T) {
	plain, err := testBundle(t).Encode()
	if err != nil {
		t.Fatal(err)
	}
	if _, has := decodeJSON(t, string(plain))["comms_kind"]; has {
		t.Fatalf("an ordinary seat's bundle carries comms_kind: %s", plain)
	}
	// The room seat is no mail account (it is in main and meta as well), but its bundle says what it
	// is, so the seat's own CLI can refuse by that kind; only the root sets it from the declaration.
	for _, kind := range []string{proto.PurposeMailIn, proto.PurposeMailOut, proto.KindRoomSeat} {
		b := testBundle(t)
		b.CommsKind = kind
		data, err := b.Encode()
		if err != nil {
			t.Fatalf("%s: Encode: %v", kind, err)
		}
		got := decodeJSON(t, string(data))
		if len(got) != 12 || got["comms_kind"] != kind {
			t.Errorf("%s: bundle keys %d, comms_kind %s: %s", kind, len(got), got["comms_kind"], data)
		}
		back, err := DecodeBundle(data)
		if err != nil || back.CommsKind != kind {
			t.Errorf("%s: read back as %q, %v", kind, back.CommsKind, err)
		}
	}
}

func TestACommsKindThatIsNeitherMailRoomIsRefused(t *testing.T) {
	good := testBundle(t)
	good.CommsKind = proto.PurposeMailIn
	data, err := good.Encode()
	if err != nil {
		t.Fatal(err)
	}
	for name, kind := range map[string]string{
		"empty": `""`, "main": `"main"`, "reports": `"reports"`, "another case": `"Mail-In"`, "a number": `1`, "null": `null`,
	} {
		if _, err := DecodeBundle(reshape(t, string(data), "comms_kind", kind)); err == nil {
			t.Errorf("a comms_kind of %s was read", name)
		}
	}
	bad := testBundle(t)
	bad.CommsKind = "main"
	if _, err := bad.Encode(); err == nil {
		t.Error("a bundle with comms_kind main was written")
	}
}

// The held form is the same bundle with a claim, and carries the kind too.
func TestAHeldCommsBundleCarriesItsKind(t *testing.T) {
	h := HeldBundle{Bundle: testBundle(t), Claim: mustClaim(t, "00112233aabbccdd")}
	h.CommsKind = proto.PurposeMailOut
	data, err := h.Encode()
	if err != nil {
		t.Fatal(err)
	}
	back, err := DecodeHeldBundle(data)
	if err != nil || back.CommsKind != proto.PurposeMailOut {
		t.Fatalf("a held comms bundle read back as %q, %v", back.CommsKind, err)
	}
}
