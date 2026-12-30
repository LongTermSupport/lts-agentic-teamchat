package rules

import (
	"errors"
	"go/ast"
	"go/build"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// moduleRoot is the root module the rules judge, seen from this package's directory.
const moduleRoot = "../.."

// scopeKind is what a declared scope names.
type scopeKind int

const (
	scopePackage  scopeKind = iota // one package of the module, by its path below the module
	scopeFile                      // one file of one package of the module
	scopeTree                      // a directory of the module and every package below it
	scopeExternal                  // a package of another module, by its full import path
	scopeFixture                   // a root an analysistest fixture stands the module at
)

// scopeRow is one package, file or tree a rule names: a scope it judges, an owner it exempts, a
// table row's package.
type scopeRow struct {
	rule  string
	owner string
	kind  scopeKind
}

// declaredScopes is every scope the rules declare, read from the rules' own constants and tables.
func declaredScopes() []scopeRow {
	var rows []scopeRow
	add := func(rule string, kind scopeKind, owners ...string) {
		for _, o := range owners {
			rows = append(rows, scopeRow{rule: rule, owner: o, kind: kind})
		}
	}
	allow := func(rule string, table []allowance) {
		for _, a := range table {
			add(rule, scopePackage, a.pkg)
		}
	}
	add("project_class_without_detail", scopePackage, classPackage)
	for _, r := range classRecords {
		add("project_class_without_detail", scopePackage, r.pkg)
	}
	add("project_agent_branch", scopePackage, teamchatAgentPkg, teamchatStatePkg, teamchatWirePkg, teamchatCLIPkg)
	for pkg := range launchNames {
		add("project_agent_branch", scopePackage, pkg)
	}
	for pkg := range launchStructs {
		add("project_agent_branch", scopePackage, pkg)
	}
	allow("project_agent_branch", agentBranches)
	add("project_hostname_read", scopeFile, hostnameFile)
	add("project_failures_file", scopePackage, "paths", "internal/failures")
	add("project_token_board_leak", scopeTree, tokenBoardTree)
	add("project_token_board_leak", scopePackage, tokenBoardLibrary)
	add("project_token_board_leak", scopeFile, tokenBoardSeam)
	add("project_memory_ahead_of_store", scopePackage, teamchatEnginePkg)
	for _, a := range absenceTexts {
		add("project_coordinator_absence", scopePackage, a.pkg)
	}
	add("project_questions_item_by_room", scopePackage, questionsItemScope...)
	add("project_inbox_socket_dir", scopeFile, inboxSocketFile)
	add("project_room_default", scopePackage, teamchatProtoPkg)
	add("project_room_default", scopePackage, roomDefaultScope...)
	add("project_trust_class_unproven", scopePackage, trustProtoPkg)
	add("project_lifecycle_turn", scopePackage, lifecycleEndsPkg, lifecycleNoticePkg)
	allow("project_fakeclock_count", waiterCountAllowances)
	for _, p := range protocolStdin {
		add("project_foreign_strict_parse", scopePackage, p.pkg)
	}
	add("project_foreign_strict_parse", scopeExternal, stdinreadPkg)
	add("project_floor_by_time", scopePackage, floorStatePkg)
	add("project_floor_by_time", scopeTree, memberTrees...)
	add("project_keeper_log_barrier", scopePackage, keeperPkg, teamchatPathsPkg)
	allow("project_keeper_log_barrier", keeperLogReaders)
	add("project_messages_loop", scopePackage, matrixPackage)
	add("project_start_error_only_logged", scopePackage, linkPkg)
	allow("project_start_error_only_logged", startPathFunctions)
	add("project_problem_error_text", scopePackage, problemPackage)
	add("project_refusal_reason_text", scopePackage, refusalProtoPkg, refusalExitsPkg)
	add("project_seat_hold_unrecorded", scopePackage, seatPkg)
	add("project_question_unresolved", scopePackage, teamchatTeam)
	for _, c := range questionCarriers {
		add("project_question_unresolved", scopePackage, c.pkg)
	}
	add("project_acting_coordinator_write", scopePackage, "internal/apply", "internal/restore")
	allow("project_identity_fold", identityFoldAllowances)
	add("project_transport_home", scopePackage, transportOwners...)
	add("project_foreign_strict_parse", scopePackage, teamchatAdminPkg)
	allow("project_test_conn_read", connReadAllowances)
	add("project_seat_number_text", scopeTree, seatTextTrees...)
	allow("project_seat_number_text", seatTextAllowances)
	add("project_role_branch", scopeTree, "proto", "internal/roles")
	add("fixtures", scopeFixture, fixtureRoots...)
	return rows
}

// moduleLayout is the module path and every package directory of the root module, by its path
// below the module ("" for the root), outside qa, testdata, dot directories and untracked.
func moduleLayout(t *testing.T) (string, []string) {
	t.Helper()
	modPath := goModModule(t)
	seen := map[string]bool{}
	err := filepath.WalkDir(moduleRoot, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, relErr := filepath.Rel(moduleRoot, p)
		if relErr != nil {
			return relErr
		}
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			name := d.Name()
			if rel != "." && (strings.HasPrefix(name, ".") || name == "testdata" || rel == "qa" || rel == "untracked") {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(rel, ".go") {
			dir := path.Dir(rel)
			if dir == "." {
				dir = ""
			}
			seen[dir] = true
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	pkgs := make([]string, 0, len(seen))
	for p := range seen {
		pkgs = append(pkgs, p)
	}
	slices.Sort(pkgs)
	return modPath, pkgs
}

// goModModule is the module path the root module's go.mod declares.
func goModModule(t *testing.T) string {
	t.Helper()
	for line := range strings.Lines(readGoMod(t)) {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(line), "module "); ok {
			return strings.TrimSpace(rest)
		}
	}
	t.Fatal("go.mod at the module root names no module")
	return ""
}

// readGoMod is the root module's go.mod.
func readGoMod(t *testing.T) string {
	t.Helper()
	gomod, err := os.ReadFile(filepath.Join(moduleRoot, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	return string(gomod)
}

// matching is the module packages ownedBy takes a package owner to be.
func matching(modPath string, pkgs []string, owner string) []string {
	var got []string
	for _, p := range pkgs {
		full := modPath
		if p != "" {
			full += "/" + p
		}
		if ownedBy(full, owner) {
			got = append(got, p)
		}
	}
	return got
}

// A rule scoped to a package, a file or a tree judges nothing, and an allowance row exempts
// nobody, when the path it names is not where the module keeps that code, and nothing goes red.
// Every declared
// scope names a package (or a file of one) that exists in the module, and ownedBy takes each
// package owner to exactly one package of it, so an owner never also matches a namesake elsewhere.
func TestEveryScopeNamesOneModulePackage(t *testing.T) {
	modPath, pkgs := moduleLayout(t)
	if modPath != modulePath {
		t.Fatalf("the rules anchor owners at %q, but the module is %q", modulePath, modPath)
	}
	gomod := readGoMod(t)
	for _, r := range declaredScopes() {
		switch r.kind {
		case scopePackage:
			checkPackageOwner(t, modPath, pkgs, r)
		case scopeFile:
			checkPackageOwner(t, modPath, pkgs, scopeRow{rule: r.rule, owner: path.Dir(r.owner), kind: scopePackage})
			if _, statErr := os.Stat(filepath.Join(moduleRoot, filepath.FromSlash(r.owner))); statErr != nil {
				t.Errorf("%s: file %q is not in the module: %v", r.rule, r.owner, statErr)
			}
		case scopeTree:
			if r.owner != "" && !slices.ContainsFunc(pkgs, func(p string) bool { return p == r.owner || strings.HasPrefix(p, r.owner+"/") }) {
				t.Errorf("%s: tree %q holds no package of the module", r.rule, r.owner)
			}
		case scopeExternal:
			if !requires(gomod, r.owner) {
				t.Errorf("%s: %q is in no module the root module requires", r.rule, r.owner)
			}
		case scopeFixture:
			if !fixtureRootExists(t, r.owner) {
				t.Errorf("fixture root %q is under no testdata src directory", r.owner)
			}
		}
	}
}

// An owner is anchored at the module root (or a fixture's root): "state" is the module's state
// and never its member/state, nor a namesake in another module; test variants are the package.
func TestOwnedByIsAnchoredAtTheModuleRoot(t *testing.T) {
	cases := []struct {
		pkgPath, owner string
		want           bool
	}{
		{modulePath + "/state", "state", true},
		{modulePath + "/member/state", "state", false},
		{modulePath + "/member/state", "member/state", true},
		{modulePath + "/member/state_test", "member/state", true},
		{modulePath + "/member/state [" + modulePath + "/member/state.test]", "member/state", true},
		{"example.com/other/member/state", "member/state", false},
		{"fix/member/state", "member/state", true},
		{"other/member/state", "member/state", false},
		{"seathold/bad/seat", "seat", true},
	}
	for _, c := range cases {
		if got := ownedBy(c.pkgPath, c.owner); got != c.want {
			t.Errorf("ownedBy(%q, %q) = %v, want %v", c.pkgPath, c.owner, got, c.want)
		}
	}
	if !inModule(modulePath+"/cmd/teamchat-loadgen") || inModule("other/outsidetls") {
		t.Error("inModule takes the whole module, and nothing outside it")
	}
	// qa is a module of its own below the root: the rules judge teamchat, not themselves.
	for _, p := range []string{modulePath + "/qa", modulePath + "/qa/rules", modulePath + "/qa/rules_test"} {
		if inModule(p) {
			t.Errorf("inModule(%q): the qa module is not teamchat's", p)
		}
	}
	if !inModule(modulePath + "/quota") {
		t.Error(`inModule: a package whose name starts "qa" is not the qa module`)
	}
}

// checkPackageOwner is the check of one package owner: it exists, and ownedBy takes it to it alone.
func checkPackageOwner(t *testing.T, modPath string, pkgs []string, r scopeRow) {
	t.Helper()
	if r.owner == "qa" || strings.HasPrefix(r.owner, "qa/") {
		t.Errorf("%s: %q is in the qa module, which no rule judges, so the row would match nothing", r.rule, r.owner)
		return
	}
	if !slices.Contains(pkgs, r.owner) {
		t.Errorf("%s: package %q is not in the module", r.rule, r.owner)
		return
	}
	if got := matching(modPath, pkgs, r.owner); len(got) != 1 {
		t.Errorf("%s: owner %q is taken to %d packages of the module, %q; it must be one", r.rule, r.owner, len(got), got)
	}
}

// fixtureRootExists is whether the root is a directory of a testdata src tree.
func fixtureRootExists(t *testing.T, root string) bool {
	t.Helper()
	srcs, err := filepath.Glob(filepath.Join("testdata", "*", "src"))
	if err != nil {
		t.Fatal(err)
	}
	for _, src := range append(srcs, filepath.Join("testdata", "src")) {
		info, statErr := os.Stat(filepath.Join(src, filepath.FromSlash(root)))
		if statErr == nil && info.IsDir() {
			return true
		}
		if statErr != nil && !errors.Is(statErr, fs.ErrNotExist) {
			t.Fatal(statErr)
		}
	}
	return false
}

// requires is whether go.mod requires a module the import path is in.
func requires(gomod, importPath string) bool {
	for line := range strings.Lines(gomod) {
		fields := strings.Fields(strings.TrimPrefix(strings.TrimSpace(line), "require "))
		if len(fields) >= 2 && (importPath == fields[0] || strings.HasPrefix(importPath, fields[0]+"/")) {
			return true
		}
	}
	return false
}

// Every string in the rules' code that names a package of the module, or a path shaped like one,
// is a declared scope: a new owner, scope or table row the detector above does not read fails
// here, so it cannot be added without being checked against the module.
func TestEveryModulePathInTheRulesIsDeclared(t *testing.T) {
	_, pkgs := moduleLayout(t)
	declared := map[string]bool{}
	for _, r := range declaredScopes() {
		declared[r.owner] = true
	}
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, parseErr := parser.ParseFile(fset, name, nil, parser.SkipObjectResolution)
		if parseErr != nil {
			t.Fatal(parseErr)
		}
		imports := map[*ast.BasicLit]bool{}
		for _, spec := range f.Imports {
			imports[spec.Path] = true
		}
		ast.Inspect(f, func(n ast.Node) bool {
			lit, ok := n.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING || imports[lit] {
				return true
			}
			v, unqErr := strconv.Unquote(lit.Value)
			if unqErr != nil {
				t.Fatalf("%s: %v", fset.Position(lit.Pos()), unqErr)
			}
			if pathShaped(v, pkgs) && !declared[v] {
				t.Errorf("%s: %q names a module path no declared scope reads (add it to declaredScopes)", fset.Position(lit.Pos()), v)
			}
			return true
		})
	}
}

// pathShaped is whether a string names a package of the module, or is shaped like a path below
// it: no space, not absolute, no dotted host element, and not a standard library package.
func pathShaped(v string, pkgs []string) bool {
	if v != "" && slices.Contains(pkgs, v) {
		return true
	}
	if !strings.Contains(v, "/") || strings.ContainsAny(v, " \t\n") || strings.HasPrefix(v, "/") {
		return false
	}
	if strings.Contains(strings.SplitN(v, "/", 2)[0], ".") {
		return false
	}
	p, err := build.Default.Import(v, "", build.FindOnly)
	return err != nil || !p.Goroot
}
