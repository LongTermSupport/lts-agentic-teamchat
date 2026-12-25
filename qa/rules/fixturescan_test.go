package rules

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/go-qa-ci/placeholders"
)

// The folded copies of the test files go to the real secret scanner, with the configuration
// generated from the pinned list. The scanner is a seam, so the cases here are unit tests and only
// one test runs the real binary.

type fakeScanner struct {
	findings []finding
	err      error
	gotDir   map[string][]byte
	gotCfg   []byte
}

func (f *fakeScanner) Scan(dir string, config []byte) ([]finding, error) {
	f.gotCfg = config
	f.gotDir = map[string][]byte{}
	var paths []string
	walkErr := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			paths = append(paths, path)
		}
		return err
	})
	if walkErr != nil {
		return nil, walkErr
	}
	for _, path := range paths {
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return nil, err
		}
		body, err := os.ReadFile(filepath.Clean(path))
		if err != nil {
			return nil, err
		}
		f.gotDir[filepath.ToSlash(rel)] = body
	}
	return f.findings, f.err
}

func loadList(t *testing.T) placeholders.List {
	t.Helper()
	list, err := placeholders.Load()
	if err != nil {
		t.Fatalf("the pinned list does not load: %v", err)
	}
	return list
}

func TestCheckFixtureSourcesGivesTheScannerEachCopyAndTheGeneratedConfiguration(t *testing.T) {
	list := loadList(t)
	sc := &fakeScanner{}
	sources := map[string][]byte{"a/x_test.go": []byte("package a\n"), "b_test.go": []byte("package b\n")}
	msgs, err := checkFixtureSources(sc, list, sources)
	if err != nil || len(msgs) != 0 {
		t.Fatalf("a scan with no finding must pass: %v %v", msgs, err)
	}
	for name, want := range sources {
		if !bytes.Equal(sc.gotDir[name], want) {
			t.Fatalf("the scanner saw %q for %s, want %q", sc.gotDir[name], name, want)
		}
	}
	if !bytes.Equal(sc.gotCfg, list.GitleaksConfig()) {
		t.Fatal("the scanner was not given the configuration generated from the list")
	}
}

func TestCheckFixtureSourcesNamesTheOriginalPositionAndAListedShape(t *testing.T) {
	list := loadList(t)
	sc := &fakeScanner{findings: []finding{{File: "a/x_test.go", Line: 3, Rule: "some-rule"}}}
	msgs, err := checkFixtureSources(sc, list, map[string][]byte{"a/x_test.go": []byte("package a\n")})
	if err != nil || len(msgs) != 1 {
		t.Fatalf("want one message, got %v %v", msgs, err)
	}
	row := list.Rows()[0]
	for _, want := range []string{"a/x_test.go:3", "some-rule", row.Kind, row.Example} {
		if !strings.Contains(msgs[0], want) {
			t.Fatalf("message %q lacks %q", msgs[0], want)
		}
	}
}

func TestCheckFixtureSourcesFailsWhenTheScannerFails(t *testing.T) {
	sc := &fakeScanner{err: errors.New("the scanner could not run")}
	msgs, err := checkFixtureSources(sc, loadList(t), map[string][]byte{"a_test.go": []byte("package a\n")})
	if err == nil || len(msgs) != 0 {
		t.Fatalf("a scan that could not run has no verdict: %v %v", msgs, err)
	}
}

func TestCheckFixtureSourcesFailsOnAFindingInAFileItWasNotGiven(t *testing.T) {
	sc := &fakeScanner{findings: []finding{{File: "other.go", Line: 1, Rule: "r"}}}
	if _, err := checkFixtureSources(sc, loadList(t), map[string][]byte{"a_test.go": []byte("package a\n")}); err == nil {
		t.Fatal("a finding in a file it did not write cannot be placed, and must fail")
	}
}
