package rules

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/LongTermSupport/go-qa-ci/placeholders"
	"golang.org/x/tools/go/packages"
)

// collectFixtureSources returns every _test.go file under root (leaving out .git), by its
// slash-separated path relative to root.
//
// A file of a package that loads and type checks is returned folded: the module at root, a nested
// module with its own go.mod, and a file behind a build constraint, loaded again with the tags its
// constraint names. A file no load reaches (a testdata directory, a module or tagged load that did
// not succeed) is not skipped: its string literals joined with + are folded without types, and
// raw names why it was not type checked. The module at root must load and type check: a check that
// could not reach a verdict is a failure.
func collectFixtureSources(root string) (sources map[string][]byte, raw map[string]string, err error) {
	root, err = filepath.Abs(root)
	if err != nil {
		return nil, nil, fmt.Errorf("fixture check: the root has no absolute path: %w", err)
	}
	sources, raw = map[string][]byte{}, map[string]string{}
	if err := foldModule(root, root, "", sources); err != nil {
		return nil, nil, err
	}
	failed := map[string]string{}
	var modules, onDisk []string
	walkErr := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == ".git" {
				return filepath.SkipDir
			}
			if path == root {
				return nil
			}
			if _, statErr := os.Stat(filepath.Join(path, "go.mod")); statErr == nil {
				modules = append(modules, path)
			} else if !os.IsNotExist(statErr) {
				return statErr
			}
			return nil
		}
		if strings.HasSuffix(path, "_test.go") {
			onDisk = append(onDisk, path)
		}
		return nil
	})
	if walkErr != nil {
		return nil, nil, fmt.Errorf("fixture check: the files under %s could not be listed: %w", root, walkErr)
	}
	for _, dir := range modules {
		if loadErr := foldModule(dir, root, "", sources); loadErr != nil {
			failed[dir] = loadErr.Error()
		}
	}
	if err := foldTagged(root, onDisk, modules, sources, failed); err != nil {
		return nil, nil, err
	}
	for _, path := range onDisk {
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return nil, nil, fmt.Errorf("fixture check: %s is not under %s: %w", path, root, err)
		}
		rel = filepath.ToSlash(rel)
		if _, done := sources[rel]; done {
			continue
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return nil, nil, fmt.Errorf("fixture check: %s: %w", rel, err)
		}
		folded, err := foldLiterals(src)
		if err != nil {
			return nil, nil, fmt.Errorf("fixture check: %s: %w", rel, err)
		}
		sources[rel] = folded
		raw[rel] = rawReason(rel, path, failed)
	}
	return sources, raw, nil
}

// foldTagged loads again, with the tags its constraint names, the module of every file the loads so
// far did not reach and that has a build constraint. A load that fails leaves its files to the
// caller, with its error on record under the module and tags.
func foldTagged(root string, onDisk, modules []string, sources map[string][]byte, failed map[string]string) error {
	groups := map[string][]string{}
	for _, path := range onDisk {
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return fmt.Errorf("fixture check: %s is not under %s: %w", path, root, err)
		}
		if _, done := sources[filepath.ToSlash(rel)]; done {
			continue
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("fixture check: %s: %w", filepath.ToSlash(rel), err)
		}
		tags, err := buildTags(src)
		if err != nil {
			return fmt.Errorf("fixture check: %s: %w", filepath.ToSlash(rel), err)
		}
		if len(tags) == 0 {
			continue
		}
		key := moduleOf(root, path, modules) + "\x00" + strings.Join(tags, ",")
		groups[key] = append(groups[key], path)
	}
	keys := make([]string, 0, len(groups))
	for key := range groups {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		dir, tags, _ := strings.Cut(key, "\x00")
		if loadErr := foldModule(dir, root, tags, sources); loadErr != nil {
			for _, path := range groups[key] {
				failed[path] = "its build tags " + tags + " did not load: " + loadErr.Error()
			}
		}
	}
	return nil
}

// moduleOf is the directory of the module a file belongs to: the nearest go.mod above it, or root.
func moduleOf(root, path string, modules []string) string {
	best := root
	for _, dir := range modules {
		if strings.HasPrefix(path, dir+string(filepath.Separator)) && len(dir) > len(best) {
			best = dir
		}
	}
	return best
}

// rawReason says why a file was not type checked. A module that did not load names the longest
// such module above the file.
func rawReason(rel, path string, failed map[string]string) string {
	if why, ok := failed[path]; ok {
		return why
	}
	dirs := make([]string, 0, len(failed))
	for dir := range failed {
		dirs = append(dirs, dir)
	}
	slices.SortFunc(dirs, func(a, b string) int { return len(b) - len(a) })
	for _, dir := range dirs {
		if strings.HasPrefix(path, dir+string(filepath.Separator)) {
			return "its module did not load: " + failed[dir]
		}
	}
	for _, part := range strings.Split(rel, "/") {
		if part == "testdata" {
			return "a testdata directory is not loaded"
		}
	}
	return "no load reached it"
}

// foldModule loads every package of the module at dir with its test files (and the given build
// tags, when there are any), type checks them, and adds the folded copy of each test file not yet
// in out under its path relative to root. A file that belongs to several test variants of a package
// is folded once. A package that does not load or type check is an error naming it, and nothing of
// the load is added.
func foldModule(dir, root, tags string, out map[string][]byte) error {
	cfg := &packages.Config{
		Mode:  packages.NeedName | packages.NeedFiles | packages.NeedSyntax | packages.NeedTypes | packages.NeedTypesInfo | packages.NeedImports | packages.NeedDeps,
		Dir:   dir,
		Tests: true,
	}
	if tags != "" {
		cfg.BuildFlags = []string{"-tags=" + tags}
	}
	pkgs, err := packages.Load(cfg, "./...")
	if err != nil {
		return fmt.Errorf("fixture check: the packages of %s did not load: %w", dir, err)
	}
	staged := map[string][]byte{}
	for _, pkg := range pkgs {
		if len(pkg.Errors) > 0 {
			return fmt.Errorf("fixture check: package %s does not load: %v", pkg.ID, pkg.Errors[0])
		}
		for _, file := range pkg.Syntax {
			name := pkg.Fset.PositionFor(file.Pos(), false).Filename
			if !strings.HasSuffix(name, "_test.go") {
				continue
			}
			rel, err := filepath.Rel(root, name)
			if err != nil {
				return fmt.Errorf("fixture check: %s is not under %s: %w", name, root, err)
			}
			rel = filepath.ToSlash(rel)
			if _, done := staged[rel]; done {
				continue
			}
			src, err := os.ReadFile(name)
			if err != nil {
				return fmt.Errorf("fixture check: %s: %w", rel, err)
			}
			folded, err := foldConstantStrings(pkg.Fset, file, pkg.TypesInfo, src)
			if err != nil {
				return fmt.Errorf("fixture check: %s: %w", rel, err)
			}
			staged[rel] = folded
		}
	}
	for rel, src := range staged {
		if _, done := out[rel]; !done {
			out[rel] = src
		}
	}
	return nil
}

// checkFixtureTree is the whole check over what collectFixtureSources returned: the scan, and on
// every finding in a file that was not type checked, the reason.
func checkFixtureTree(sc fixtureScanner, list placeholders.List, sources map[string][]byte, raw map[string]string) ([]string, error) {
	msgs, err := checkFixtureSources(sc, list, sources)
	if err != nil {
		return nil, err
	}
	for i, m := range msgs {
		if file, _, ok := strings.Cut(m, ":"); ok && raw[file] != "" {
			msgs[i] = m + " [not type checked: " + raw[file] + "]"
		}
	}
	return msgs, nil
}
