package rules

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/LongTermSupport/go-qa-ci/placeholders"
)

// finding is one value the secret scanner reported in a folded copy.
type finding struct {
	File string // path relative to the directory the copies were written in
	Line int
	Rule string
}

// fixtureScanner is the secret scanner as the fixture check calls it: the files under dir, scanned
// with the given configuration, no git history. The real one runs the gitleaks release the gate
// installs; a fake stands in for it in the unit tests.
type fixtureScanner interface {
	Scan(dir string, config []byte) ([]finding, error)
}

// checkFixtureSources writes each folded copy under a temporary directory by its own relative name,
// has the scanner read them with the configuration generated from the list, and returns one message
// per finding, at the position in the original file (the copy keeps every line where it was). A scan
// that could not run, or a finding in a file the check did not write, is an error: a check that
// could not reach a verdict is a failure.
func checkFixtureSources(sc fixtureScanner, list placeholders.List, sources map[string][]byte) (msgs []string, err error) {
	dir, err := os.MkdirTemp("", "fixture-scan-")
	if err != nil {
		return nil, fmt.Errorf("fixture check: no directory for the folded copies: %w", err)
	}
	defer func() {
		if rmErr := os.RemoveAll(dir); rmErr != nil && err == nil {
			msgs, err = nil, fmt.Errorf("fixture check: the folded copies were not removed: %w", rmErr)
		}
	}()
	for name, body := range sources {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return nil, fmt.Errorf("fixture check: %s: %w", name, err)
		}
		if err := os.WriteFile(path, body, 0o600); err != nil {
			return nil, fmt.Errorf("fixture check: %s: %w", name, err)
		}
	}
	found, err := sc.Scan(dir, list.GitleaksConfig())
	if err != nil {
		return nil, fmt.Errorf("fixture check: the secret scan did not run: %w", err)
	}
	for _, f := range found {
		name := filepath.ToSlash(f.File)
		if _, ok := sources[name]; !ok {
			return nil, fmt.Errorf("fixture check: the scanner reported %s:%d, a file the check did not write", f.File, f.Line)
		}
		msgs = append(msgs, fmt.Sprintf("%s:%d: the secret scan flags this value (rule %s); use a clearly fake shape from the list: %s", name, f.Line, f.Rule, shapes(list)))
	}
	sort.Strings(msgs)
	return msgs, nil
}

// shapes names each kind of the list with its example, the value a fixture starts from.
func shapes(list placeholders.List) string {
	seen := map[string]bool{}
	var parts []string
	for _, row := range list.Rows() {
		if seen[row.Kind] {
			continue
		}
		seen[row.Kind] = true
		parts = append(parts, fmt.Sprintf("%s %q", row.Kind, row.Example))
	}
	return strings.Join(parts, ", ")
}
