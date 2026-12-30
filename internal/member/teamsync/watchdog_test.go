package teamsync

import (
	"strings"
	"testing"
	"time"
)

// parkedHere says it has started, from inside itself, and blocks until release is closed, so a stack
// of every goroutine taken after started names it.
func parkedHere(started chan<- struct{}, release <-chan struct{}) {
	close(started)
	<-release
}

// A watchdog that ends a hung run says which test, how long it was given, how many cpus the run had and
// how loaded the host was, and carries the stack of every goroutine, so the failure names the wait it
// was in and shows whether the runner was starved (issue 104).
func TestTheWatchdogReportNamesTheTestTheCpusTheLoadAndEveryStack(t *testing.T) {
	release := make(chan struct{})
	defer close(release)
	started := make(chan struct{})
	go parkedHere(started, release)
	<-started
	report := watchdogReport("TestSomething", 5*time.Minute)
	for _, want := range []string{"TestSomething", "5m0s", "cpus", "load", "parkedHere"} {
		if !strings.Contains(report, want) {
			t.Errorf("the watchdog report does not say %q:\n%s", want, report)
		}
	}
}
