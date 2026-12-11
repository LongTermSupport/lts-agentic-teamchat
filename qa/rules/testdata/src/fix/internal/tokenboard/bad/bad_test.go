package bad

import (
	"os"
	"testing"
)

// A test plants credential-shaped values and reads fakes; it is not judged.
func TestPlant(t *testing.T) {
	t.Setenv("CCY_OAUTH_TOKEN", "planted")
	if os.Getenv("CCY_OAUTH_TOKEN") == "" {
		t.Fatal("planted variable not set")
	}
	if _, err := os.ReadFile("fake-home/" + ".credentials.json"); err == nil {
		t.Fatal("fake home holds no file")
	}
}
