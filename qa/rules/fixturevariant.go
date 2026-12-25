package rules

import (
	"fmt"
	"go/ast"
	"go/build/constraint"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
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
// its constraint (//go:build or // +build). ok is false when nothing satisfies it. A tag that names
// an operating system or an architecture is the platform, not a -tags entry: the toolchain does not
// take those as tags. A file with no constraint and no platform in its name has the zero variant.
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
	osCands, archCands := []string{nameOS}, []string{nameArch}
	if nameOS == "" {
		osCands = append([]string{""}, osTags...)
	}
	if nameArch == "" {
		archCands = append([]string{""}, archTags...)
	}
	for _, size := range subsetSizes(len(free)) {
		for _, goos := range osCands {
			for _, goarch := range archCands {
				for _, subset := range subsetsOf(free, size) {
					if satisfies(expr, goos, goarch, subset) {
						return variant{goos: goos, goarch: goarch, tags: strings.Join(subset, ",")}, true, nil
					}
				}
			}
		}
	}
	return variant{}, false, nil
}

// satisfies evaluates the constraint under a platform (empty is the host's, which only matters for
// unix) and a set of tags.
func satisfies(expr constraint.Expr, goos, goarch string, tags []string) bool {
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
		case goos != "" && tag == goos, goarch != "" && tag == goarch:
			return true
		}
		return chosen[tag]
	})
}

func subsetSizes(n int) []int {
	sizes := make([]int, n+1)
	for i := range sizes {
		sizes[i] = i
	}
	return sizes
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

// lenientImporter resolves what the source importer can and gives any other path an empty,
// complete package, so a directory whose imports do not resolve still type checks as far as it can.
type lenientImporter struct {
	real types.Importer
}

func (l lenientImporter) Import(path string) (*types.Package, error) {
	if pkg, err := l.real.Import(path); err == nil {
		return pkg, nil
	}
	pkg := types.NewPackage(path, filepath.Base(path))
	pkg.MarkComplete()
	return pkg, nil
}

// foldDirectory type checks the .go files of dir as the packages they declare, as far as they will
// check: an import that does not resolve is an error recorded, not a stop, and the named
// constants of the package (every file of the directory) get their values all the same. It returns
// the folded copy of each wanted file, by file name, and the first type error (nil when the
// directory checked clean). A file that does not parse is an error: it has no verdict.
func foldDirectory(dir string, wanted []string) (folded map[string][]byte, typeErr error, err error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, nil, fmt.Errorf("the directory %s could not be read: %w", dir, err)
	}
	fset := token.NewFileSet()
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
	imp := lenientImporter{real: importer.ForCompiler(fset, "source", nil)}
	folded = map[string][]byte{}
	for pkgName, files := range byPackage {
		info := &types.Info{Types: map[ast.Expr]types.TypeAndValue{}}
		conf := types.Config{
			Importer:    imp,
			FakeImportC: true,
			Error: func(e error) {
				if typeErr == nil {
					typeErr = e
				}
			},
		}
		if _, checkErr := conf.Check(pkgName, fset, files, info); checkErr != nil && typeErr == nil {
			typeErr = checkErr
		}
		for _, file := range files {
			if !contains(wanted, names[file]) {
				continue
			}
			src, err := os.ReadFile(filepath.Join(dir, names[file]))
			if err != nil {
				return nil, nil, fmt.Errorf("%s: %w", filepath.Join(dir, names[file]), err)
			}
			out, err := foldConstantStrings(fset, file, info, src)
			if err != nil {
				return nil, nil, fmt.Errorf("%s: %w", filepath.Join(dir, names[file]), err)
			}
			folded[names[file]] = out
		}
	}
	for _, name := range wanted {
		if _, ok := folded[name]; !ok {
			return nil, nil, fmt.Errorf("%s was not among the files of %s", name, dir)
		}
	}
	return folded, typeErr, nil
}

func contains(list []string, item string) bool {
	for _, s := range list {
		if s == item {
			return true
		}
	}
	return false
}
