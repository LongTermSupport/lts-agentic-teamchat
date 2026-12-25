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
	raw := map[string]rawFile{"a_test.go": {reason: "one"}, "b_test.go": {reason: "one"}, "c_test.go": {reason: "two"}}
	if got := rawSummary(raw); got != "2 files: one; 1 file: two; uses of a name from an unresolved import: 0" {
		t.Fatalf("got %q", got)
	}
	withDetail := map[string]rawFile{"a_test.go": {reason: "one", typeErr: "/x/a.go:1: y"}, "b_test.go": {reason: "one", typeErr: "/x/b.go:2: z"}}
	if got := rawSummary(withDetail); got != "2 files: one; uses of a name from an unresolved import: 0" {
		t.Fatalf("a per-file detail must not split the count: %q", got)
	}
	withImports := map[string]rawFile{
		"a_test.go": {reason: "one", typeErr: "x", unresolved: []string{"m/a", "m/b"}},
		"b_test.go": {reason: "one", typeErr: "y", unresolved: []string{"m/a"}, uses: []string{"b_test.go:4 m/a", "b_test.go:9 m/a"}},
	}
	if got := rawSummary(withImports); got != "2 files: one; imports that resolve nowhere: m/a, m/b; uses of a name from an unresolved import: 2" {
		t.Fatalf("the residue must be named once by import path: %q", got)
	}
	// A type error whose own text holds the words of the display string must not be read as the
	// parts of it: the count comes from the fields.
	lookalike := map[string]rawFile{"a_test.go": {reason: "one", typeErr: "x; imports that resolve nowhere: m/z, m/y; uses of an unresolved import: q, r"}}
	if got := rawSummary(lookalike); got != "1 file: one; uses of a name from an unresolved import: 0" {
		t.Fatalf("a type error's text must not be counted as imports or uses: %q", got)
	}
	if got := rawSummary(nil); got != "every file was type checked" {
		t.Fatalf("got %q", got)
	}
}
