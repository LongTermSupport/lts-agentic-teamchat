package ctl

import "testing"

// Plan 00038: the root of the process table the default check reads is the host's unless a test
// names another. Nothing but a test builds the field: no flag, variable or file reaches it.
func TestTheDefaultProcRootIsTheHosts(t *testing.T) {
	if got := (Config{}).procRoot(); got != "/proc" {
		t.Errorf("the default process table root is %q, want /proc", got)
	}
	if got := (Config{Proc: "/somewhere"}).procRoot(); got != "/somewhere" {
		t.Errorf("a named root gave %q, want /somewhere", got)
	}
}
