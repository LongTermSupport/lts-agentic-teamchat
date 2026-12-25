package rules

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/tools/go/packages"
)

// collectFixtureSources returns every _test.go file under root (leaving out .git), by its
// slash-separated path relative to root. A file of a package that loads and type checks, in the
// module at root or in a nested module with its own go.mod, is returned folded. A file that was not
// reached (behind a build constraint, in a testdata directory, or in a module that did not load) is
// not skipped: it is returned as written, and raw names the reason. The module at root must load
// and type check: a check that could not reach a verdict is a failure.
func collectFixtureSources(root string) (sources map[string][]byte, raw map[string]string, err error) {
	root, err = filepath.Abs(root)
	if err != nil {
		return nil, nil, fmt.Errorf("fixture check: the root %s has no absolute path: %w", root, err)
	}
	sources, raw = map[string][]byte{}, map[string]string{}
	if err := foldModule(root, root, sources); err != nil {
		return nil, nil, err
	}
	failed := map[string]string{}
	var onDisk []string
	walkErr := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == ".git" {
				return filepath.SkipDir
			}
			if path != root {
				if _, statErr := os.Stat(filepath.Join(path, "go.mod")); statErr == nil {
					if loadErr := foldModule(path, root, sources); loadErr != nil {
						failed[path] = loadErr.Error()
					}
				} else if !os.IsNotExist(statErr) {
					return statErr
				}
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
		sources[rel] = src
		raw[rel] = rawReason(rel, path, failed)
	}
	return sources, raw, nil
}

// rawReason says why a file was not folded.
func rawReason(rel, path string, failed map[string]string) string {
	for dir, why := range failed {
		if strings.HasPrefix(path, dir+string(filepath.Separator)) {
			return "its module did not load: " + why
		}
	}
	for _, part := range strings.Split(rel, "/") {
		if part == "testdata" {
			return "a testdata directory is not loaded"
		}
	}
	return "a build constraint or an unloaded package kept it out of the load"
}

// foldModule loads every package of the module at dir with its test files, type checks them, and
// adds the folded copy of each test file to out under its path relative to root. A file that
// belongs to several test variants of a package is folded once. A package that does not load or type
// check is an error naming it, and nothing of the module is added.
func foldModule(dir, root string, out map[string][]byte) error {
	cfg := &packages.Config{
		Mode:  packages.NeedName | packages.NeedFiles | packages.NeedSyntax | packages.NeedTypes | packages.NeedTypesInfo | packages.NeedImports | packages.NeedDeps,
		Dir:   dir,
		Tests: true,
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
		out[rel] = src
	}
	return nil
}
