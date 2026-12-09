package declare

import "testing"

// A Lightning entry that omits lightning_diagnostics reads true, as the install plays default it;
// an explicit false reads false; an Element entry is unchanged (the key is refused there).
func TestALightningEntryDefaultsDiagnosticsOn(t *testing.T) {
	cases := map[string]struct {
		entries []map[string]any
		want    []bool
	}{
		"absent on lightning, false, true": {[]map[string]any{
			{"team": "alpha", "client": "lightning"},
			{"team": "beta", "client": "lightning", "lightning_diagnostics": false},
		}, []bool{true, false}},
		"explicit true": {[]map[string]any{
			{"team": "alpha", "client": "lightning", "lightning_diagnostics": true},
			{"team": "beta"},
		}, []bool{true, false}},
	}
	for name, c := range cases {
		d := validDecl()
		elementEntries(c.entries...)(d)
		got, err := Decode(encode(t, d))
		if err != nil {
			t.Fatalf("%s: Decode: %v", name, err)
		}
		for i, w := range c.want {
			if got.Element[i].LightningDiagnostics != w {
				t.Errorf("%s: entry %d (%s): LightningDiagnostics = %v, want %v", name, i, got.Element[i].Team, got.Element[i].LightningDiagnostics, w)
			}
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
