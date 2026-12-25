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
// slash-separated path relative to root, folded: each constant string expression is one literal.
//
// The module at root and each nested module (its own go.mod) load and type check. A file the
// default load leaves out for its build constraint or its name (an operating system or an
// architecture) is loaded again as the platform and tags that satisfy it. A file no load reaches (a
// testdata directory, a module that did not load) is type checked as far as its directory checks,
// imports left unresolved, which still gives every named constant of the package its value. raw
// names, for a file that was not type checked completely, why: its finding says so. The module at
// root must load and type check: a check that could not reach a verdict is a failure.
func collectFixtureSources(root string) (sources map[string][]byte, raw map[string]string, err error) {
	root, err = filepath.Abs(root)
	if err != nil {
		return nil, nil, fmt.Errorf("fixture check: the root has no absolute path: %w", err)
	}
	sources, raw = map[string][]byte{}, map[string]string{}
	if err := foldModule(root, root, variant{}, nil, sources); err != nil {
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
		if loadErr := foldModule(dir, root, variant{}, nil, sources); loadErr != nil {
			failed[dir] = loadErr.Error()
		}
	}
	if err := foldVariants(root, onDisk, modules, sources, failed); err != nil {
		return nil, nil, err
	}
	if err := foldUnreached(root, onDisk, sources, raw, failed); err != nil {
		return nil, nil, err
	}
	return sources, raw, nil
}

// foldVariants loads again the module of every file the loads so far did not reach (a testdata
// directory is not loadable and is left to foldUnreached), as the variant that satisfies the file:
// the platform and tags its constraint and its name ask for. A load that fails leaves its files to
// foldUnreached, with the error on record against each. A constraint nothing satisfies is named the
// same way.
func foldVariants(root string, onDisk, modules []string, sources map[string][]byte, failed map[string]string) error {
	var plats platforms
	var platsErr error
	havePlats := false
	groups := map[string][]string{}
	variants := map[string]variant{}
	for _, path := range onDisk {
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return fmt.Errorf("fixture check: %s is not under %s: %w", path, root, err)
		}
		rel = filepath.ToSlash(rel)
		if _, done := sources[rel]; done || inTestdata(rel) {
			continue
		}
		src, err := os.ReadFile(filepath.Clean(path))
		if err != nil {
			return fmt.Errorf("fixture check: %s: %w", rel, err)
		}
		if !havePlats {
			plats, platsErr = toolchainPlatforms()
			havePlats = true
		}
		if platsErr != nil {
			return fmt.Errorf("fixture check: %w", platsErr)
		}
		v, ok, err := variantFor(path, src, plats)
		if err != nil {
			return fmt.Errorf("fixture check: %s: %w", rel, err)
		}
		if !ok {
			failed[path] = "no platform and tags satisfy its constraint"
			continue
		}
		if v == (variant{}) {
			continue
		}
		key := moduleOf(root, path, modules) + "\x00" + fmt.Sprintf("%+v", v)
		groups[key] = append(groups[key], path)
		variants[key] = v
	}
	keys := make([]string, 0, len(groups))
	for key := range groups {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		dir, _, _ := strings.Cut(key, "\x00")
		v := variants[key]
		if loadErr := foldModule(dir, root, v, packagePatterns(dir, groups[key]), sources); loadErr != nil {
			for _, path := range groups[key] {
				failed[path] = fmt.Sprintf("its variant %+v did not load: %s", v, loadErr)
			}
		}
	}
	return nil
}

// foldUnreached type checks, directory by directory and as far as each checks, the files no load
// reached, and puts a reason in raw for each whose directory did not check clean.
func foldUnreached(root string, onDisk []string, sources map[string][]byte, raw, failed map[string]string) error {
	byDir, dirs, err := unreachedByDir(root, onDisk, sources)
	if err != nil {
		return err
	}
	for _, dir := range dirs {
		names := make([]string, 0, len(byDir[dir]))
		for _, path := range byDir[dir] {
			names = append(names, filepath.Base(path))
		}
		fold, err := foldDirectory(dir, names)
		if err != nil {
			return fmt.Errorf("fixture check: %w", err)
		}
		for _, path := range byDir[dir] {
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return fmt.Errorf("fixture check: %s is not under %s: %w", path, root, err)
			}
			rel = filepath.ToSlash(rel)
			sources[rel] = fold.files[filepath.Base(path)]
			if _, bad := failed[path]; bad || fold.typeErr != nil {
				raw[rel] = unreachedReason(rel, path, failed, fold)
			}
		}
	}
	return nil
}

// unreachedByDir groups the files no load reached by directory, and lists the directories in order.
func unreachedByDir(root string, onDisk []string, sources map[string][]byte) (map[string][]string, []string, error) {
	byDir := map[string][]string{}
	for _, path := range onDisk {
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return nil, nil, fmt.Errorf("fixture check: %s is not under %s: %w", path, root, err)
		}
		if _, done := sources[filepath.ToSlash(rel)]; done {
			continue
		}
		byDir[filepath.Dir(path)] = append(byDir[filepath.Dir(path)], path)
	}
	dirs := make([]string, 0, len(byDir))
	for dir := range byDir {
		dirs = append(dirs, dir)
	}
	sort.Strings(dirs)
	return byDir, dirs, nil
}

// unreachedReason is why a file of a directory that did not check clean was not fully type checked.
func unreachedReason(rel, path string, failed map[string]string, fold dirFold) string {
	reason := rawReason(rel, path, failed)
	if fold.typeErr != nil {
		reason += "; its type check had errors, the first: " + oneLineText(fold.typeErr.Error())
	}
	if len(fold.unresolved) > 0 {
		reason += "; imports that resolve nowhere: " + strings.Join(fold.unresolved, ", ")
	}
	if uses := usesIn(fold.uses, filepath.Base(path)); len(uses) > 0 {
		reason += "; uses of an unresolved import: " + strings.Join(uses, ", ")
	}
	return reason
}

// usesIn is the uses ("file:line import-path") that belong to the file of that name.
func usesIn(uses []string, name string) []string {
	var out []string
	for _, u := range uses {
		if strings.HasPrefix(u, name+":") {
			out = append(out, u)
		}
	}
	return out
}

func inTestdata(rel string) bool {
	return slices.Contains(strings.Split(rel, "/"), "testdata")
}

// oneLineText is a type error as one short line, for the report.
func oneLineText(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > 120 {
		s = s[:120] + "..."
	}
	return s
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

// rawReason says why a file was not loaded as a package. A module that did not load names the
// longest such module above the file.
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
	if inTestdata(rel) {
		return "a testdata directory is not loaded"
	}
	return "no load reached it"
}

// packagePatterns are the package patterns of the directories of the given files, relative to the
// module at dir: a variant is loaded by the packages of its files, never as the whole module,
// since another package of the module may have nothing buildable for the platform.
func packagePatterns(dir string, files []string) []string {
	seen := map[string]bool{}
	for _, f := range files {
		rel, err := filepath.Rel(dir, filepath.Dir(f))
		if err != nil || rel == "." {
			seen["."] = true
			continue
		}
		seen["./"+filepath.ToSlash(rel)] = true
	}
	return sortedKeys(seen)
}

// foldModule loads the packages of the module at dir that patterns name (every package when there
// are none) with their test files, as the variant given (its platform, as GOOS and GOARCH, and its
// tags; the zero variant is the host's with no tags), type checks them, and adds the folded copy of
// each test file not yet in out under its path relative to root. A file that belongs to several
// test variants of a package is folded once. A package that does not load or type check is an
// error naming it, and nothing of the load is added.
func foldModule(dir, root string, v variant, patterns []string, out map[string][]byte) error {
	cfg := &packages.Config{
		Mode:  packages.NeedName | packages.NeedFiles | packages.NeedSyntax | packages.NeedTypes | packages.NeedTypesInfo | packages.NeedImports | packages.NeedDeps,
		Dir:   dir,
		Tests: true,
	}
	if v.tags != "" {
		cfg.BuildFlags = []string{"-tags=" + v.tags}
	}
	if v.goos != "" || v.goarch != "" {
		cfg.Env = append(os.Environ(), "CGO_ENABLED=0")
		if v.goos != "" {
			cfg.Env = append(cfg.Env, "GOOS="+v.goos)
		}
		if v.goarch != "" {
			cfg.Env = append(cfg.Env, "GOARCH="+v.goarch)
		}
	}
	if len(patterns) == 0 {
		patterns = []string{"./..."}
	}
	pkgs, err := packages.Load(cfg, patterns...)
	if err != nil {
		return fmt.Errorf("fixture check: the packages of %s did not load: %w", dir, err)
	}
	staged := map[string][]byte{}
	for _, pkg := range pkgs {
		if len(pkg.Errors) > 0 {
			return fmt.Errorf("fixture check: package %s does not load: %w", pkg.ID, pkg.Errors[0])
		}
		if err := foldPackage(pkg, root, staged); err != nil {
			return err
		}
	}
	for rel, src := range staged {
		if _, done := out[rel]; !done {
			out[rel] = src
		}
	}
	return nil
}

// foldPackage adds the folded copy of each test file of a loaded package to staged, once each.
func foldPackage(pkg *packages.Package, root string, staged map[string][]byte) error {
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
		src, err := os.ReadFile(filepath.Clean(name))
		if err != nil {
			return fmt.Errorf("fixture check: %s: %w", rel, err)
		}
		folded, err := foldConstantStrings(pkg.Fset, file, pkg.TypesInfo, src)
		if err != nil {
			return fmt.Errorf("fixture check: %s: %w", rel, err)
		}
		staged[rel] = folded
	}
	return nil
}

// checkFixtureTree is the whole check over what collectFixtureSources returned: the scan, and on
// every finding in a file that was not type checked completely, the reason.
func checkFixtureTree(sc fixtureScanner, list placeholders.List, sources map[string][]byte, raw map[string]string) ([]string, error) {
	msgs, err := checkFixtureSources(sc, list, sources)
	if err != nil {
		return nil, err
	}
	for i, m := range msgs {
		if file, _, ok := strings.Cut(m, ":"); ok && raw[file] != "" {
			msgs[i] = m + " [not fully type checked: " + raw[file] + "]"
		}
	}
	return msgs, nil
}
