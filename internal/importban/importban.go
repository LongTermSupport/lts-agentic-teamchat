// Package importban finds the code that reaches a banned import. The check is on what the module
// contains, not on what one build happens to select: every Go file under the module is read
// whatever its build constraints, and the packages it depends on are listed for each system and
// cgo setting it is built for. The bus never speaks a mail protocol, so nothing it builds or tests
// may pull in a mail client.
//
// Known limits: dependencies are listed for every operating system the toolchain lists (with one
// architecture each) and cgo on and off, so third-party code under a tag nothing sets, or one that
// differs only by architecture, is unseen (the module's own files are read for every constraint);
// and the walk is wider than the build on purpose, testdata and nested modules included, so a
// banned import in a fixture is a finding.
package importban

import (
	"context"
	"errors"
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// listTemplate prints one line per package: its import path, its directory and each package it
// imports directly, split by a bar that no path or import holds.
const listTemplate = `{{.ImportPath}}|{{.Dir}}|{{join .Imports " "}}|{{with .Error}}{{.Err}}{{end}}`

// noFilesForSystem is a listing error that is no failure: a package of the module that has no
// file for the system being listed (a Linux-only package listed for Windows). Any other error is
// one, bar needsCgo.
const noFilesForSystem = "build constraints exclude all Go files"

// needsCgo is the other: a system the toolchain builds only with cgo (android, ios) cannot be
// listed with cgo off. The same system is listed with cgo on in the same run, so it is covered.
const needsCgo = "requires external (cgo) linking, but cgo is not enabled"

// cgoSettings are the cgo settings each operating system is listed with.
var cgoSettings = []string{"0", "1"}

// target is an operating system with one architecture it is built for.
type target struct{ goos, goarch string }

// targets is every operating system the toolchain can build for, once each, with the first
// architecture the toolchain lists for it: the toolchain's own list, never one of ours.
func targets(ctx context.Context) ([]target, error) {
	out, err := exec.CommandContext(ctx, "go", "tool", "dist", "list").Output()
	if err != nil {
		return nil, fmt.Errorf("importban: go tool dist list failed: %w", err)
	}
	var all []target
	seen := map[string]bool{}
	for _, line := range strings.Fields(string(out)) {
		goos, goarch, ok := strings.Cut(line, "/")
		if !ok || goos == "" || goarch == "" {
			return nil, fmt.Errorf("importban: go tool dist list printed %q, not os/arch", line)
		}
		if !seen[goos] {
			seen[goos] = true
			all = append(all, target{goos, goarch})
		}
	}
	if len(all) == 0 {
		return nil, errors.New("importban: go tool dist list printed nothing")
	}
	return all, nil
}

// protocolElements are the path elements that name a mail protocol: a package that is not the
// module's own and has one in its path is banned whether or not the list names it.
var protocolElements = []string{"imap", "smtp", "pop3", "jmap"}

// Offending lists what reaches a banned import, one line each. A file of the module at dir that
// imports one is "<file> imports <path>", the file relative to dir, read whatever its build
// constraints; a package outside the module that imports one on any system it is listed for is
// "<package> imports <path>". A path is banned when it is a listed one or lies under it, or, for a
// package the module does not own, when an element of its path is a mail protocol. The list is a
// known limit: a client nobody listed and whose path names no protocol passes. A listing that could
// not run, or a file that does not parse, is an error and never an empty result.
func Offending(ctx context.Context, dir string, patterns, banned []string) ([]string, error) {
	if len(patterns) == 0 {
		return nil, errors.New("importban: no package pattern to list")
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, fmt.Errorf("importban: %s has no absolute path: %w", dir, err)
	}
	own, err := modulePath(abs)
	if err != nil {
		return nil, err
	}
	b := banning{list: banned, own: own}
	found := map[string]bool{}
	if err := b.readFiles(abs, found); err != nil {
		return nil, err
	}
	all, err := targets(ctx)
	if err != nil {
		return nil, err
	}
	for _, tgt := range all {
		for _, cgo := range cgoSettings {
			if err := b.listDependencies(ctx, abs, patterns, tgt, cgo, found); err != nil {
				return nil, err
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

// banning is what makes an import banned: the list, and the module whose own packages are exempt
// from the protocol-element rule.
type banning struct {
	list []string
	own  string
}

// isBanned reports whether path is a listed one or lies under one, or, outside the module, names a
// mail protocol in one of its elements.
func (b banning) isBanned(path string) bool {
	for _, name := range b.list {
		if path == name || strings.HasPrefix(path, name+"/") {
			return true
		}
	}
	first, _, _ := strings.Cut(path, "/")
	if !strings.Contains(first, ".") || path == b.own || strings.HasPrefix(path, b.own+"/") {
		return false
	}
	for _, element := range strings.Split(path, "/") {
		for _, protocol := range protocolElements {
			if element == protocol {
				return true
			}
		}
	}
	return false
}

// modulePath is the module line of the go.mod in dir.
func modulePath(dir string) (string, error) {
	body, err := os.ReadFile(filepath.Join(dir, "go.mod"))
	if err != nil {
		return "", fmt.Errorf("importban: the module at %s has no go.mod: %w", dir, err)
	}
	for _, line := range strings.Split(string(body), "\n") {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(line), "module "); ok {
			return strings.Trim(strings.TrimSpace(rest), `"`), nil
		}
	}
	return "", fmt.Errorf("importban: the go.mod in %s names no module", dir)
}

// readFiles reads the imports of every Go file under dir, build constraints ignored.
func (b banning) readFiles(dir string, found map[string]bool) error {
	files, err := goFilesUnder(dir)
	if err != nil {
		return err
	}
	fset := token.NewFileSet()
	for _, path := range files {
		imports, err := importsOf(fset, path)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return fmt.Errorf("importban: %s is not under %s: %w", path, dir, err)
		}
		for _, imp := range imports {
			if b.isBanned(imp) {
				found[filepath.ToSlash(rel)+" imports "+imp] = true
			}
		}
	}
	return nil
}

// goFilesUnder is every .go file under dir, whatever its name or constraints, but not the .git
// directory's.
func goFilesUnder(dir string) ([]string, error) {
	var files []string
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && d.Name() == ".git" {
			return filepath.SkipDir
		}
		if !d.IsDir() && strings.HasSuffix(d.Name(), ".go") {
			files = append(files, path)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("importban: %s could not be walked: %w", dir, err)
	}
	return files, nil
}

// importsOf is the import paths a Go file declares, read from its header alone.
func importsOf(fset *token.FileSet, path string) ([]string, error) {
	file, err := parser.ParseFile(fset, filepath.Clean(path), nil, parser.ImportsOnly)
	if err != nil {
		return nil, fmt.Errorf("importban: %s does not parse: %w", path, err)
	}
	out := make([]string, 0, len(file.Imports))
	for _, spec := range file.Imports {
		imp, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			return nil, fmt.Errorf("importban: %s has an import that is no string: %w", path, err)
		}
		out = append(out, imp)
	}
	return out, nil
}

// listDependencies lists the packages reachable from patterns, test imports included, as built for
// one system and cgo setting, and records each package outside the module that imports a banned
// path. The module's own packages are the files' already.
func (b banning) listDependencies(ctx context.Context, dir string, patterns []string, tgt target, cgo string, found map[string]bool) error {
	goos := tgt.goos
	cmd := exec.CommandContext(ctx, "go", append([]string{"list", "-e", "-deps", "-test", "-f", listTemplate}, patterns...)...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOOS="+goos, "GOARCH="+tgt.goarch, "CGO_ENABLED="+cgo)
	out, err := cmd.Output()
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return fmt.Errorf("importban: go list failed in %s for %s with cgo %s: %w: %s", dir, goos, cgo, err, strings.TrimSpace(string(exit.Stderr)))
		}
		return fmt.Errorf("importban: go list could not run in %s: %w", dir, err)
	}
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		parts := strings.SplitN(line, "|", 4)
		if len(parts) != 4 {
			return fmt.Errorf("importban: a listing line has no four parts: %q", line)
		}
		if listingFailed(parts[3], cgo) {
			return fmt.Errorf("importban: %s did not load for %s with cgo %s: %s", parts[0], goos, cgo, parts[3])
		}
		if underDir(parts[1], dir) {
			continue
		}
		for _, imp := range strings.Fields(parts[2]) {
			if b.isBanned(imp) {
				found[packageOf(parts[0])+" imports "+imp] = true
			}
		}
	}
	return nil
}

// listingFailed is whether a package's listing error is a failure: any error is, bar a package with
// no file for the system (noFilesForSystem) and, with cgo off, a system built only with cgo (needsCgo).
func listingFailed(listingErr, cgo string) bool {
	switch {
	case listingErr == "", strings.Contains(listingErr, noFilesForSystem):
		return false
	case cgo == "0" && strings.Contains(listingErr, needsCgo):
		return false
	}
	return true
}

// underDir reports whether path is dir or lies under it.
func underDir(path, dir string) bool {
	return path == dir || strings.HasPrefix(path, dir+string(filepath.Separator))
}

// packageOf is an import path without the mark a test variant of it carries in a listing
// ("p [p.test]" is p).
func packageOf(path string) string {
	name, _, _ := strings.Cut(path, " [")
	return name
}
