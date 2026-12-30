package declare

import (
	"maps"
	"strings"
	"testing"
)

// A team's `nicknames` (Plan 00023, issue 160): an optional map of agent handle to a short label,
// read strictly like `duties`. The handle stays the identity; the label is shown to a person.

func TestNicknamesDecode(t *testing.T) {
	tm, err := decodeTeam0(t, func(m map[string]any) {
		m["nicknames"] = map[string]any{podman2: "Scribe", host3: "laptop-2"}
	})
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	want := map[string]string{podman2: "Scribe", host3: "laptop-2"}
	if !maps.Equal(tm.Nicknames, want) {
		t.Fatalf("nicknames %v, want %v", tm.Nicknames, want)
	}
}

// The nicknames travel in team.json, which is read strictly, and a team that declares none writes
// no key, so its file is as it was.
func TestNicknamesRoundTripThroughTheTeamFile(t *testing.T) {
	tm, err := decodeTeam0(t, func(m map[string]any) {
		m["nicknames"] = map[string]any{podman2: "Scribe"}
	})
	if err != nil {
		t.Fatal(err)
	}
	back, err := DecodeTeamFile(tm.Canonical())
	if err != nil {
		t.Fatalf("DecodeTeamFile: %v", err)
	}
	if !maps.Equal(back.Nicknames, tm.Nicknames) {
		t.Errorf("nicknames %v, want %v", back.Nicknames, tm.Nicknames)
	}
	none, err := decodeTeam0(t, func(map[string]any) {})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(none.Canonical()), "nicknames") {
		t.Error("a team with no nicknames wrote the key")
	}
}

func TestNicknamesAbsentIsNone(t *testing.T) {
	tm, err := decodeTeam0(t, func(map[string]any) {})
	if err != nil || tm.Nicknames != nil {
		t.Fatalf("nicknames %v, %v", tm.Nicknames, err)
	}
}

// The limits: 1 to 24 code points; letters, digits, space, hyphen and underscore; no leading or
// trailing space and none doubled; never a handle's shape; unique in the team without case.
func TestNicknamesRefuseWhatBreaksTheLimits(t *testing.T) {
	long := strings.Repeat("x", 25)
	for name, nick := range map[string]string{
		"empty":           "",
		"too long":        long,
		"leading space":   " Scribe",
		"trailing space":  "Scribe ",
		"doubled space":   "Two  Words",
		"an at sign":      "me@host",
		"a colon":         "a:b",
		"a plus":          "a+b",
		"a dot":           "a.b",
		"a control":       "a\tb",
		"a handle's form": "myrepo.9+desk.podman",
	} {
		_, err := decodeTeam0(t, func(m map[string]any) {
			m["nicknames"] = map[string]any{podman2: nick}
		})
		if err == nil {
			t.Errorf("%s: %q was accepted", name, nick)
		}
	}
}

func TestNicknamesAtTheLimitsAreAccepted(t *testing.T) {
	for _, nick := range []string{"x", strings.Repeat("y", 24), "Ünï cödé", "a-b_c d"} {
		if _, err := decodeTeam0(t, func(m map[string]any) {
			m["nicknames"] = map[string]any{podman2: nick}
		}); err != nil {
			t.Errorf("%q was refused: %v", nick, err)
		}
	}
}

func TestNicknamesAreUniqueWithoutCase(t *testing.T) {
	_, err := decodeTeam0(t, func(m map[string]any) {
		m["nicknames"] = map[string]any{podman2: "Scribe", host3: "scribe"}
	})
	if err == nil {
		t.Fatal("two seats wearing the same label, apart from case, were accepted")
	}
}

// The comparison folds case fully: "Straße" and "STRASSE" are one label.
func TestNicknamesAreUniqueUnderFullCaseFolding(t *testing.T) {
	_, err := decodeTeam0(t, func(m map[string]any) {
		m["nicknames"] = map[string]any{podman2: "Straße", host3: "STRASSE"}
	})
	if err == nil {
		t.Fatal("two labels that fold to one were accepted")
	}
}

func TestNicknamesNameAgentHandlesOnly(t *testing.T) {
	for _, key := range []string{"not a handle", ""} {
		if _, err := decodeTeam0(t, func(m map[string]any) {
			m["nicknames"] = map[string]any{key: "Scribe"}
		}); err == nil {
			t.Errorf("a nickname for %q was accepted", key)
		}
	}
	if _, err := decodeTeam0(t, func(m map[string]any) {
		m["nicknames"] = []any{"Scribe"}
	}); err == nil {
		t.Error("an array was accepted for nicknames")
	}
	if _, err := decodeTeam0(t, func(m map[string]any) {
		m["nicknames"] = map[string]any{podman2: 7}
	}); err == nil {
		t.Error("a number was accepted as a nickname")
	}
}
