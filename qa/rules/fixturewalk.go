package rules

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/tools/go/packages"
)

// collectFixtureSources loads every package of the module at root with its test files, type checks
// them, and returns the folded copy of each test file by its slash-separated path relative to root.
// A file that belongs to several test variants of a package is folded once. A package that does not
// load or type check is an error naming it: a check that could not reach a verdict is a failure.
func collectFixtureSources(root string) (map[string][]byte, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("fixture check: the root %s has no absolute path: %w", root, err)
	}
	cfg := &packages.Config{
		Mode:  packages.NeedName | packages.NeedFiles | packages.NeedSyntax | packages.NeedTypes | packages.NeedTypesInfo | packages.NeedImports | packages.NeedDeps,
		Dir:   root,
		Tests: true,
	}
	pkgs, err := packages.Load(cfg, "./...")
	if err != nil {
		return nil, fmt.Errorf("fixture check: the packages of %s did not load: %w", root, err)
	}
	out := map[string][]byte{}
	for _, pkg := range pkgs {
		if len(pkg.Errors) > 0 {
			return nil, fmt.Errorf("fixture check: package %s does not load: %v", pkg.ID, pkg.Errors[0])
		}
		for _, file := range pkg.Syntax {
			name := pkg.Fset.PositionFor(file.Pos(), false).Filename
			if !strings.HasSuffix(name, "_test.go") {
				continue
			}
			rel, err := filepath.Rel(root, name)
			if err != nil {
				return nil, fmt.Errorf("fixture check: %s is not under %s: %w", name, root, err)
			}
			rel = filepath.ToSlash(rel)
			if _, done := out[rel]; done {
				continue
			}
			src, err := os.ReadFile(name)
			if err != nil {
				return nil, fmt.Errorf("fixture check: %s: %w", rel, err)
			}
			folded, err := foldConstantStrings(pkg.Fset, file, pkg.TypesInfo, src)
			if err != nil {
				return nil, fmt.Errorf("fixture check: %s: %w", rel, err)
			}
			out[rel] = folded
		}
	}
	return out, nil
}
