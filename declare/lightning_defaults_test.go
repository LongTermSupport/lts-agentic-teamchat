package declare

import "testing"

// A Lightning entry that omits lightning_diagnostics reads true, as the install plays default it;
// an explicit false reads false; an Element entry is unchanged (the key is refused there).
func TestALightningEntryDefaultsDiagnosticsOn(t *testing.T) {
	d := validDecl()
	elementEntries(
		map[string]any{"team": "alpha", "client": "lightning"},
		map[string]any{"team": "beta", "client": "lightning", "lightning_diagnostics": false},
		map[string]any{"team": "gamma", "client": "lightning", "lightning_diagnostics": true},
		map[string]any{"team": "delta"},
	)(d)
	got, err := Decode(encode(t, d))
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	want := []bool{true, false, true, false}
	for i, w := range want {
		if got.Element[i].LightningDiagnostics != w {
			t.Errorf("entry %d (%s): LightningDiagnostics = %v, want %v", i, got.Element[i].Team, got.Element[i].LightningDiagnostics, w)
		}
	}
	if !DefaultLightningDiagnostics() {
		t.Fatal("the shared default for a Lightning team's diagnostics must be true")
	}
}

// A bare Lightning entry with a tripwire is accepted and reads diagnostics on, the play's meaning.
func TestABareLightningEntryWithATripwireReadsDiagnosticsOn(t *testing.T) {
	d := validDecl()
	elementEntries(map[string]any{
		"team": "alpha", "client": "lightning",
		"lightning_tripwire": map[string]any{"trip": "3G", "max": "4G"},
	})(d)
	got, err := Decode(encode(t, d))
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if e := got.Element[0]; !e.LightningDiagnostics || e.LightningTripwire == nil {
		t.Fatalf("read %+v", e)
	}
}
