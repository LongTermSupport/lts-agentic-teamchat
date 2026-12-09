package unitfiles

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/v1names"
)

// The line every system unit carries is the one v1names keeps, exported here so a consumer that
// strips it from a unit's text before it judges the rest holds no copy of it.
func TestInaccessiblePathsIsTheLineEverySystemUnitCarries(t *testing.T) {
	if InaccessiblePaths != v1names.InaccessiblePaths || !strings.HasPrefix(InaccessiblePaths, "InaccessiblePaths=") {
		t.Fatalf("InaccessiblePaths = %q", InaccessiblePaths)
	}
	carried := 0
	for _, f := range Files() {
		if strings.Contains(f.Text, InaccessiblePaths) {
			carried++
		}
	}
	if carried == 0 {
		t.Fatal("no installed unit carries the line")
	}
}
