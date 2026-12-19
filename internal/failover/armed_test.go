package failover

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func armedPath(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), "armed.json")
}

func TestArmedIsOffWhereNothingWasEverWritten(t *testing.T) {
	on, err := Armed(armedPath(t))
	if err != nil || on {
		t.Fatalf("Armed = %v, %v; want false, nil for a host whose switch was never read", on, err)
	}
}

func TestSetArmedIsReadBack(t *testing.T) {
	path := armedPath(t)
	for _, want := range []bool{true, false, true} {
		if err := SetArmed(path, want, -1); err != nil {
			t.Fatalf("SetArmed(%v): %v", want, err)
		}
		got, err := Armed(path)
		if err != nil || got != want {
			t.Fatalf("after SetArmed(%v), Armed = %v, %v", want, got, err)
		}
	}
}

func TestArmedRefusesARecordItDidNotWrite(t *testing.T) {
	for name, body := range map[string]string{
		"not json":      "armed",
		"unknown key":   `{"v":1,"armed":true,"extra":1}`,
		"other version": `{"v":2,"armed":true}`,
		"no armed key":  `{"v":1}`,
		"after record":  `{"v":1,"armed":true} {}`,
		"armed a word":  `{"v":1,"armed":"yes"}`,
	} {
		t.Run(name, func(t *testing.T) {
			path := armedPath(t)
			if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
				t.Fatal(err)
			}
			on, err := Armed(path)
			if err == nil {
				t.Fatalf("Armed = %v, nil; an unreadable marker must be an error, never off", on)
			}
			if !strings.Contains(err.Error(), path) {
				t.Fatalf("the error does not name the file: %v", err)
			}
		})
	}
}
