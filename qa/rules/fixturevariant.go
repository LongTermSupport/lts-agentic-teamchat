package rules

import (
	"errors"
	"fmt"
	"go/ast"
	"go/build"
	"go/build/constraint"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"

	"golang.org/x/tools/go/packages"
)

// platforms are the operating systems and architectures the Go toolchain builds for.
type platforms struct {
	oses, arches map[string]bool
}

// toolchainPlatforms asks the toolchain itself (go tool dist list), so no list is kept here.
func toolchainPlatforms() (platforms, error) {
	out, err := exec.Command("go", "tool", "dist", "list").Output()
	if err != nil {
		return platforms{}, fmt.Errorf("the toolchain's platforms could not be listed: %w", err)
	}
	p := platforms{oses: map[string]bool{}, arches: map[string]bool{}}
	for _, line := range strings.Fields(string(out)) {
		goos, goarch, ok := strings.Cut(line, "/")
		if !ok {
			return platforms{}, fmt.Errorf("the toolchain listed %q, not os/arch", line)
		}
		p.oses[goos], p.arches[goarch] = true, true
	}
	return p, nil
}

func (p platforms) sortedOSes() []string   { return sortedKeys(p.oses) }
func (p platforms) sortedArches() []string { return sortedKeys(p.arches) }

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// variant is what a file needs to be in a load: the platform its name or constraint names (empty is
// the host's) and the tags that satisfy its constraint.
type variant struct {
	goos, goarch, tags string
}

var unixSystems = map[string]bool{
	"aix": true, "android": true, "darwin": true, "dragonfly": true, "freebsd": true, "hurd": true,
	"illumos": true, "ios": true, "linux": true, "netbsd": true, "openbsd": true, "solaris": true,
}

// maxFreeTags bounds the subsets tried: a constraint with more free tags than this is an error, not
// a guess.
const maxFreeTags = 12

// constraintOf is the build constraint that heads a file, before its package clause: the //go:build
// line, else the // +build lines joined as one that holds when every line holds. A file with none
// has a nil constraint. A constraint that does not parse is an error: there is no verdict on a file
// whose constraint is unknown.
func constraintOf(src []byte) (constraint.Expr, error) {
	var goBuild constraint.Expr
	var plus []constraint.Expr
	for _, line := range strings.Split(string(src), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "package ") {
			break
		}
		if !constraint.IsGoBuild(line) && !constraint.IsPlusBuild(line) {
			continue
		}
		expr, err := constraint.Parse(line)
		if err != nil {
			return nil, fmt.Errorf("the build constraint %q does not parse: %w", line, err)
		}
		if constraint.IsGoBuild(line) {
			if goBuild == nil {
				goBuild = expr
			}
			continue
		}
		plus = append(plus, expr)
	}
	if goBuild != nil || len(plus) == 0 {
		return goBuild, nil
	}
	joined := plus[0]
	for _, p := range plus[1:] {
		joined = &constraint.AndExpr{X: joined, Y: p}
	}
	return joined, nil
}

func tagNames(expr constraint.Expr, set map[string]bool) {
	switch e := expr.(type) {
	case *constraint.TagExpr:
		set[e.Tag] = true
	case *constraint.NotExpr:
		tagNames(e.X, set)
	case *constraint.AndExpr:
		tagNames(e.X, set)
		tagNames(e.Y, set)
	case *constraint.OrExpr:
		tagNames(e.X, set)
		tagNames(e.Y, set)
	}
}

// nameVariant is the operating system and architecture a file's name carries (name_os_test.go,
// name_arch_test.go, name_os_arch_test.go).
func nameVariant(file string, p platforms) (goos, goarch string) {
	base := strings.TrimSuffix(strings.TrimSuffix(filepath.Base(file), ".go"), "_test")
	parts := strings.Split(base, "_")
	n := len(parts)
	switch {
	case n >= 3 && p.oses[parts[n-2]] && p.arches[parts[n-1]]:
		return parts[n-2], parts[n-1]
	case n >= 2 && p.arches[parts[n-1]]:
		return "", parts[n-1]
	case n >= 2 && p.oses[parts[n-1]]:
		return parts[n-1], ""
	}
	return "", ""
}

// variantFor picks the platform and the smallest set of tags that satisfy the file: its name, and
// its constraint (//go:build or // +build). The platforms the constraint names (and the host's) are
// tried first; when none satisfies it, every platform of the toolchain is. ok is false when nothing
// satisfies it. A tag that names an operating system or an architecture is the platform, not a
// -tags entry: the toolchain does not take those as tags. The empty platform is the host's. A file
// with no constraint and no platform in its name has the zero variant.
func variantFor(file string, src []byte, p platforms) (v variant, ok bool, err error) {
	expr, err := constraintOf(src)
	if err != nil {
		return variant{}, false, err
	}
	nameOS, nameArch := nameVariant(file, p)
	if expr == nil {
		return variant{goos: nameOS, goarch: nameArch}, true, nil
	}
	set := map[string]bool{}
	tagNames(expr, set)
	var osTags, archTags, free []string
	for tag := range set {
		switch {
		case p.oses[tag]:
			osTags = append(osTags, tag)
		case p.arches[tag]:
			archTags = append(archTags, tag)
		case !strings.HasPrefix(tag, "go1.") && tag != "unix":
			free = append(free, tag)
		}
	}
	sort.Strings(osTags)
	sort.Strings(archTags)
	sort.Strings(free)
	if len(free) > maxFreeTags {
		return variant{}, false, fmt.Errorf("the constraint of %s has %d free tags, more than the %d tried", file, len(free), maxFreeTags)
	}
	named := [2][]string{{nameOS}, {nameArch}}
	if nameOS == "" {
		named[0] = append([]string{""}, osTags...)
	}
	if nameArch == "" {
		named[1] = append([]string{""}, archTags...)
	}
	every := [2][]string{named[0], named[1]}
	if nameOS == "" {
		every[0] = append([]string{""}, p.sortedOSes()...)
	}
	if nameArch == "" {
		every[1] = append([]string{""}, p.sortedArches()...)
	}
	for _, cands := range [][2][]string{named, every} {
		if v, ok := searchVariant(expr, free, cands[0], cands[1]); ok {
			return v, true, nil
		}
	}
	return variant{}, false, nil
}

// searchVariant tries each platform pair and, smallest first, each subset of the free tags.
func searchVariant(expr constraint.Expr, free, oses, arches []string) (variant, bool) {
	for size := 0; size <= len(free); size++ {
		for _, goos := range oses {
			for _, goarch := range arches {
				for _, subset := range subsetsOf(free, size) {
					if satisfies(expr, goos, goarch, subset) {
						return variant{goos: goos, goarch: goarch, tags: strings.Join(subset, ",")}, true
					}
				}
			}
		}
	}
	return variant{}, false
}

// satisfies evaluates the constraint under a platform (empty is the host's) and a set of tags.
func satisfies(expr constraint.Expr, goos, goarch string, tags []string) bool {
	if goos == "" {
		goos = runtime.GOOS
	}
	if goarch == "" {
		goarch = runtime.GOARCH
	}
	chosen := map[string]bool{}
	for _, t := range tags {
		chosen[t] = true
	}
	return expr.Eval(func(tag string) bool {
		switch {
		case strings.HasPrefix(tag, "go1."):
			return true
		case tag == "unix":
			return unixSystems[goos]
		case tag == goos, tag == goarch:
			return true
		}
		return chosen[tag]
	})
}

// subsetsOf is every subset of items with exactly size members, in order.
func subsetsOf(items []string, size int) [][]string {
	var out [][]string
	var walk func(start int, picked []string)
	walk = func(start int, picked []string) {
		if len(picked) == size {
			out = append(out, append([]string(nil), picked...))
			return
		}
		for i := start; i < len(items); i++ {
			walk(i+1, append(picked, items[i]))
		}
	}
	walk(0, nil)
	return out
}

// treeImporter resolves an import for a directory that is not a loadable package. A path that is a
// directory under the nearest testdata/src (the layout of an analysis test) is checked there, as
// far as it checks; any other path is asked of the source importer from the importing file's own
// directory. A path that resolves nowhere gets an empty, complete package and is recorded, so the
// check goes on and the caller knows what it could not see.
type treeImporter struct {
	fset     *token.FileSet
	dir      string
	srcRoot  string
	real     types.ImporterFrom
	cache    map[string]*types.Package
	building map[string]bool
	missing  map[string]bool
	nested   error
}

func newTreeImporter(fset *token.FileSet, dir string) (*treeImporter, error) {
	source, ok := importer.ForCompiler(fset, "source", nil).(types.ImporterFrom)
	if !ok {
		return nil, errors.New("the source importer does not resolve an import from a directory")
	}
	return &treeImporter{
		fset:     fset,
		dir:      dir,
		srcRoot:  srcRootOf(dir),
		real:     source,
		cache:    map[string]*types.Package{},
		building: map[string]bool{},
		missing:  map[string]bool{},
	}, nil
}

// loaded holds what the loader returned for an import path as one module sees it, so a package
// imported from many directories of a module is type checked once. It holds for the life of the
// process and keeps a failure as nil, which is right for a test run and would be stale in a
// long-lived one: a later reuse there would need its own cache.
var loaded sync.Map

// fromModule type checks the package at an import path as the module of the importing directory
// sees it (the source importer looks from the process's own directory, not from the file's).
func fromModule(path, dir string) (*types.Package, bool) {
	key := path + "\x00" + moduleRootOf(dir)
	if cached, ok := loaded.Load(key); ok {
		pkg, isPkg := cached.(*types.Package)
		return pkg, isPkg && pkg != nil
	}
	cfg := &packages.Config{Mode: packages.NeedName | packages.NeedTypes | packages.NeedSyntax | packages.NeedTypesInfo | packages.NeedImports | packages.NeedDeps, Dir: dir}
	pkgs, err := packages.Load(cfg, path)
	if err != nil || len(pkgs) != 1 || pkgs[0].Types == nil || len(pkgs[0].Errors) > 0 {
		loaded.Store(key, (*types.Package)(nil))
		return nil, false
	}
	loaded.Store(key, pkgs[0].Types)
	return pkgs[0].Types, true
}

// moduleRootOf is the nearest directory at or above dir that holds a go.mod, or dir itself when
// none does.
func moduleRootOf(dir string) string {
	for d := dir; d != filepath.Dir(d); d = filepath.Dir(d) {
		if _, err := os.Stat(filepath.Join(d, "go.mod")); err == nil {
			return d
		}
	}
	return dir
}

// inStdlib reports whether the path names a package of the standard library, which GOPATH layout
// puts before anything of the tree.
func inStdlib(path string) bool {
	info, err := os.Stat(filepath.Join(build.Default.GOROOT, "src", filepath.FromSlash(path)))
	return err == nil && info.IsDir()
}

// srcRootOf is the nearest enclosing directory named src that is under a testdata directory.
func srcRootOf(dir string) string {
	underTestdata := false
	for _, part := range strings.Split(filepath.ToSlash(dir), "/") {
		if part == "testdata" {
			underTestdata = true
		}
	}
	if !underTestdata {
		return ""
	}
	for d := dir; d != filepath.Dir(d); d = filepath.Dir(d) {
		if filepath.Base(d) == "src" {
			return d
		}
	}
	return ""
}

func (t *treeImporter) Import(path string) (*types.Package, error) {
	return t.ImportFrom(path, t.dir, 0)
}

func (t *treeImporter) ImportFrom(path, dir string, mode types.ImportMode) (*types.Package, error) {
	if pkg, ok := t.cache[path]; ok {
		return pkg, nil
	}
	if inStdlib(path) {
		if pkg, err := t.real.ImportFrom(path, dir, mode); err == nil {
			t.cache[path] = pkg
			return pkg, nil
		}
	}
	if t.srcRoot != "" && !t.building[path] {
		pkg, found, err := t.fromTree(path)
		if err != nil {
			return nil, err
		}
		if found {
			t.cache[path] = pkg
			return pkg, nil
		}
	}
	// Any other path: a module of the importing file, as the loader sees it from that directory,
	// whatever the path is called.
	if pkg, ok := fromModule(path, dir); ok {
		t.cache[path] = pkg
		return pkg, nil
	}
	t.missing[path] = true
	pkg := types.NewPackage(path, filepath.Base(path))
	pkg.MarkComplete()
	t.cache[path] = pkg
	return pkg, nil
}

// fromTree checks the package at srcRoot/path, when there is one, from its non-test files.
func (t *treeImporter) fromTree(path string) (pkg *types.Package, found bool, err error) {
	dir := filepath.Join(t.srcRoot, filepath.FromSlash(path))
	entries, err := os.ReadDir(filepath.Clean(dir))
	if errors.Is(err, os.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("the directory %s could not be read: %w", dir, err)
	}
	var files []*ast.File
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		file, err := parser.ParseFile(t.fset, filepath.Join(dir, e.Name()), nil, parser.SkipObjectResolution)
		if err != nil {
			return nil, false, fmt.Errorf("%s does not parse: %w", filepath.Join(dir, e.Name()), err)
		}
		files = append(files, file)
	}
	if len(files) == 0 {
		return nil, false, nil
	}
	t.building[path] = true
	conf := types.Config{Importer: t, FakeImportC: true, Error: func(e error) {
		if t.nested == nil {
			t.nested = e
		}
	}}
	pkg, checkErr := conf.Check(path, t.fset, files, nil)
	delete(t.building, path)
	if pkg == nil {
		return nil, false, fmt.Errorf("the package %s could not be checked: %w", path, checkErr)
	}
	return pkg, true, nil
}

// dirFold is what foldDirectory returns: the folded copy of each wanted file by file name; the first
// type error (nil when the directory checked clean); the import paths that resolved nowhere.
type dirFold struct {
	files      map[string][]byte
	typeErr    error
	unresolved []string
	uses       []string
}

// usesOfMissing lists, as "file:line import-path", each selector in the file that names a member of
// an import that resolved nowhere: a value the fold could not see.
func usesOfMissing(fset *token.FileSet, file *ast.File, name string, info *types.Info, missing map[string]bool) []string {
	var out []string
	ast.Inspect(file, func(n ast.Node) bool {
		sel, ok := n.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		id, ok := sel.X.(*ast.Ident)
		if !ok {
			return true
		}
		pn, ok := info.Uses[id].(*types.PkgName)
		if !ok || !missing[pn.Imported().Path()] {
			return true
		}
		if _, typed := info.Types[sel]; typed {
			return true
		}
		out = append(out, fmt.Sprintf("%s:%d %s", name, fset.Position(sel.Pos()).Line, pn.Imported().Path()))
		return true
	})
	return out
}

// foldDirectory type checks the .go files of dir as the packages they declare, as far as they will
// check: an import is resolved as treeImporter says, and one that resolves nowhere is an error on
// record and not a stop, so the named constants of the package (every file of the directory) and of
// the packages it imports still take their values. A file that does not parse is an error: it has
// no verdict.
func foldDirectory(dir string, wanted []string) (dirFold, error) {
	fset := token.NewFileSet()
	byPackage, names, err := parseDirectory(fset, dir)
	if err != nil {
		return dirFold{}, err
	}
	imp, err := newTreeImporter(fset, dir)
	if err != nil {
		return dirFold{}, err
	}
	out := dirFold{files: map[string][]byte{}}
	var pending []pendingUse
	for _, pkgName := range sortedPackageNames(byPackage) {
		files := byPackage[pkgName]
		info := &types.Info{Types: map[ast.Expr]types.TypeAndValue{}, Uses: map[*ast.Ident]types.Object{}}
		conf := types.Config{
			Importer:    imp,
			FakeImportC: true,
			Error: func(e error) {
				if out.typeErr == nil {
					out.typeErr = e
				}
			},
		}
		if _, checkErr := conf.Check(pkgName, fset, files, info); checkErr != nil && out.typeErr == nil {
			out.typeErr = checkErr
		}
		for _, file := range files {
			if !contains(wanted, names[file]) {
				continue
			}
			src, err := os.ReadFile(filepath.Clean(filepath.Join(dir, names[file])))
			if err != nil {
				return dirFold{}, fmt.Errorf("%s: %w", filepath.Join(dir, names[file]), err)
			}
			folded, err := foldConstantStrings(fset, file, info, src)
			if err != nil {
				return dirFold{}, fmt.Errorf("%s: %w", filepath.Join(dir, names[file]), err)
			}
			out.files[names[file]] = folded
			pending = append(pending, pendingUse{file: file, name: names[file], info: info, fset: fset})
		}
	}
	for _, p := range pending {
		out.uses = append(out.uses, usesOfMissing(p.fset, p.file, p.name, p.info, imp.missing)...)
	}
	for _, name := range wanted {
		if _, ok := out.files[name]; !ok {
			return dirFold{}, fmt.Errorf("%s was not among the files of %s", name, dir)
		}
	}
	if out.typeErr == nil {
		out.typeErr = imp.nested
	}
	out.unresolved = sortedKeys(imp.missing)
	return out, nil
}

// parseDirectory parses every .go file of dir, grouped by the package it declares, and names each
// file. A file that does not parse is an error: it has no verdict.
func parseDirectory(fset *token.FileSet, dir string) (map[string][]*ast.File, map[*ast.File]string, error) {
	entries, err := os.ReadDir(filepath.Clean(dir))
	if err != nil {
		return nil, nil, fmt.Errorf("the directory %s could not be read: %w", dir, err)
	}
	byPackage := map[string][]*ast.File{}
	names := map[*ast.File]string{}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") {
			continue
		}
		file, err := parser.ParseFile(fset, filepath.Join(dir, e.Name()), nil, parser.ParseComments)
		if err != nil {
			return nil, nil, fmt.Errorf("%s does not parse: %w", filepath.Join(dir, e.Name()), err)
		}
		byPackage[file.Name.Name] = append(byPackage[file.Name.Name], file)
		names[file] = e.Name()
	}
	return byPackage, names, nil
}

// pendingUse is a wanted file whose uses of unresolved imports are listed once every package of the
// directory has been checked, since which imports are missing is known only then.
type pendingUse struct {
	file *ast.File
	name string
	info *types.Info
	fset *token.FileSet
}

func sortedPackageNames(m map[string][]*ast.File) []string {
	out := make([]string, 0, len(m))
	for name := range m {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

func contains(list []string, item string) bool {
	for _, s := range list {
		if s == item {
			return true
		}
	}
	return false
}
