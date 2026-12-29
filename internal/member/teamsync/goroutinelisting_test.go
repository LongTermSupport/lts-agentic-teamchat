package teamsync

import (
	"errors"
	"strings"
	"testing"
	"time"
)

// A listing longer than its cap is cut at the cap and says so in its own text; one inside the cap
// is whole and says nothing of a cut.
func TestAGoroutineListingIsCutAtItsCapAndSaysSo(t *testing.T) {
	const small = 200
	cut := goroutineListing(small)
	if !strings.Contains(cut, "listing cut at 200 bytes") {
		t.Errorf("a listing over its cap does not say it was cut: %q", cut)
	}
	if len(cut) > small+len("\n[listing cut at 200 bytes]") {
		t.Errorf("a listing cut at %d bytes is %d bytes long", small, len(cut))
	}
	whole := goroutineListing(goroutineListingCap)
	if !strings.Contains(whole, "goroutines at the failed wait") {
		t.Errorf("the listing does not say what it is: %q", whole)
	}
	if strings.Contains(whole, "listing cut at") {
		t.Errorf("a listing inside its cap says it was cut: %q", whole)
	}
}

// The listing names where goroutines stand and carries no argument value.
func TestAGoroutineListingCarriesNoArgumentValue(t *testing.T) {
	got := goroutineListing(goroutineListingCap)
	if !strings.Contains(got, "TestAGoroutineListingCarriesNoArgumentValue") {
		t.Errorf("the listing does not name the goroutine of this test: %q", got)
	}
	if strings.Contains(got, "(0x") {
		t.Error("the listing carries argument values")
	}
}

// The text a failed clock wait is reported with carries the goroutine listing, with no variable set
// to ask for it.
func TestAFailedClockWaitCarriesTheGoroutineListing(t *testing.T) {
	w := newWorld(t)
	got := w.awaitDueFailure(errors.New("no timer was armed"), time.Second)
	for _, want := range []string{"no timer was armed", "goroutines at the failed wait"} {
		if !strings.Contains(got, want) {
			t.Errorf("a failed clock wait does not say %q: %q", want, got)
		}
	}
}

// The text a failed look is reported with carries the goroutine listing.
func TestAFailedLookCarriesTheGoroutineListing(t *testing.T) {
	w := newWorld(t)
	got := w.lookFailure(3, errors.New("a request did not finish"))
	wants := []string{"look 3: ", "a request did not finish", "goroutines at the failed wait"}
	for _, want := range wants {
		if !strings.Contains(got, want) {
			t.Errorf("a failed look does not say %q: %q", want, got)
		}
	}
}
