package rules

import (
	"strings"
	"testing"
)

// The constraint of a file is read from what heads it, before the package clause only.
func TestConstraintOfReadsOnlyTheHeader(t *testing.T) {
	for name, tc := range map[string]struct {
		src  string
		want string
	}{
		"none":         {"package a\n", ""},
		"after a doc":  {"// Copyright text.\n\n//go:build lxc\n\npackage a\n", "lxc"},
		"in the body":  {"package a\n\n// //go:build late\nvar x = 1\n", ""},
		"a plus build": {"// +build old\n\npackage a\n", "old"},
		"both":         {"//go:build new\n// +build old\n\npackage a\n", "new"},
	} {
		t.Run(name, func(t *testing.T) {
			expr, err := constraintOf([]byte(tc.src))
			if err != nil {
				t.Fatal(err)
			}
			got := ""
			if expr != nil {
				got = expr.String()
			}
			if got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestRawReasonTakesTheLongestFailedModule(t *testing.T) {
	failed := map[string]string{"/r/qa": "outer failed", "/r/qa/inner": "inner failed"}
	got := rawReason("qa/inner/x_test.go", "/r/qa/inner/x_test.go", failed)
	if !strings.Contains(got, "inner failed") {
		t.Fatalf("want the nearest module's reason, got %q", got)
	}
}

func TestRawSummaryCountsFilesByReason(t *testing.T) {
	raw := map[string]string{"a_test.go": "one", "b_test.go": "one", "c_test.go": "two"}
	if got := rawSummary(raw); got != "2 files: one; 1 file: two" {
		t.Fatalf("got %q", got)
	}
	withDetail := map[string]string{"a_test.go": "one; its type check had errors, the first: /x/a.go:1: y", "b_test.go": "one; its type check had errors, the first: /x/b.go:2: z"}
	if got := rawSummary(withDetail); got != "2 files: one" {
		t.Fatalf("a per-file detail must not split the count: %q", got)
	}
	if got := rawSummary(nil); got != "every file was type checked" {
		t.Fatalf("got %q", got)
	}
}
