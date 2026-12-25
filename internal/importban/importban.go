// Package importban finds the packages that reach a banned import, through any chain of imports and
// in tests too. It is the detector for a class: the bus never speaks a mail protocol, so nothing it
// builds or tests may pull in a mail client.
package importban

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"sort"
	"strings"
)

// listTemplate prints one line per package: its import path and each package it imports directly.
const listTemplate = `{{.ImportPath}}{{range .Imports}} {{.}}{{end}}`

// Offending lists, as "<package> imports <banned>", each package of the module at dir that imports
// a banned path directly, among everything reachable from the patterns, test files included. A path
// is banned when it is a listed one or lies under it. A listing that could not run is an error and
// never an empty result.
func Offending(ctx context.Context, dir string, patterns, banned []string) ([]string, error) {
	if len(patterns) == 0 {
		return nil, errors.New("importban: no package pattern to list")
	}
	cmd := exec.CommandContext(ctx, "go", append([]string{"list", "-deps", "-test", "-f", listTemplate}, patterns...)...)
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return nil, fmt.Errorf("importban: go list failed in %s: %w: %s", dir, err, strings.TrimSpace(string(exit.Stderr)))
		}
		return nil, fmt.Errorf("importban: go list could not run in %s: %w", dir, err)
	}
	found := map[string]bool{}
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		importer := packageOf(fields[0])
		for _, imp := range fields[1:] {
			if isBanned(imp, banned) {
				found[importer+" imports "+imp] = true
			}
		}
	}
	findings := make([]string, 0, len(found))
	for f := range found {
		findings = append(findings, f)
	}
	sort.Strings(findings)
	return findings, nil
}

// packageOf is an import path without the test variant's mark ("p [p.test]" is p).
func packageOf(path string) string {
	return strings.TrimSuffix(path, ".test")
}

// isBanned reports whether path is a banned one or lies under one.
func isBanned(path string, banned []string) bool {
	for _, b := range banned {
		if path == b || strings.HasPrefix(path, b+"/") {
			return true
		}
	}
	return false
}
