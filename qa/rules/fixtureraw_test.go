package rules

import (
	"reflect"
	"strings"
	"testing"
)

// What is done to a file no type-checked load reaches: its build tags are named so it can be loaded
// again with them, and the string literals it joins with + are folded without types.

func TestBuildTagsNamesEveryTagOfTheConstraint(t *testing.T) {
	for name, tc := range map[string]struct {
		src  string
		want []string
	}{
		"none":          {"package a\n", nil},
		"one tag":       {"//go:build neverset\n\npackage a\n", []string{"neverset"}},
		"and, not, or":  {"//go:build (b && !a) || c\n\npackage a\n", []string{"a", "b", "c"}},
		"after a doc":   {"// Copyright text.\n\n//go:build lxc\n\npackage a\n", []string{"lxc"}},
		"in the body":   {"package a\n\n// //go:build late\nvar x = 1\n", nil},
		"a plus build":  {"// +build old\n\npackage a\n", nil},
		"duplicate tag": {"//go:build x && x\n\npackage a\n", []string{"x"}},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := buildTags([]byte(tc.src))
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestBuildTagsFailsOnAConstraintThatDoesNotParse(t *testing.T) {
	if _, err := buildTags([]byte("//go:build a &&\n\npackage a\n")); err == nil {
		t.Fatal("a constraint that does not parse has no verdict and must fail")
	}
}

func TestFoldLiteralsJoinsLiteralsAndKeepsEveryLine(t *testing.T) {
	src := "package a\n\nvar k = \"AB\" +\n\t\"CD\" + \"EF\"\n\nvar after = \"x\"\n"
	got, err := foldLiterals([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got), `var k = "ABCDEF"`) {
		t.Fatalf("literals were not joined: %q", got)
	}
	if strings.Count(string(got), "\n") != strings.Count(src, "\n") {
		t.Fatalf("a line was moved: %q", got)
	}
	if !strings.Contains(string(got), "var after = \"x\"") {
		t.Fatalf("what follows was changed: %q", got)
	}
}

// Only literals are joined: a name is not resolved without types, and what is not a string
// concatenation stays as written.
func TestFoldLiteralsLeavesNamesAndNumbersAlone(t *testing.T) {
	src := "package a\n\nconst head = \"AB\"\n\nvar a = head + \"CD\"\nvar b = 1 + 2\nvar c = \"solo\"\n"
	got, err := foldLiterals([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != src {
		t.Fatalf("want it unchanged, got %q", got)
	}
}

// A file that does not parse is returned as written, and the failure is reported to the caller.
func TestFoldLiteralsReportsAFileThatDoesNotParse(t *testing.T) {
	if _, err := foldLiterals([]byte("package a\n\nvar = = \n")); err == nil {
		t.Fatal("a file that does not parse must be reported")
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
	if got := rawSummary(nil); got != "no file was scanned as written" {
		t.Fatalf("got %q", got)
	}
}
