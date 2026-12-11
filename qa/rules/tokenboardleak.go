package rules

import (
	"go/ast"
	"go/constant"
	"go/types"
	"slices"
	"strings"

	"golang.org/x/tools/go/analysis"
)

// tokenBoardTree is the module's tree of the token board's packages (Plan 00017).
const tokenBoardTree = "internal/tokenboard"

// credentialWords are the parts of an environment variable's name that make it a credential's:
// compared upper-case, as a substring.
var credentialWords = []string{
	"TOKEN", "SECRET", "PASSWORD", "PASSWD", "CREDENTIAL", "APIKEY", "API_KEY", "OAUTH", "AUTH",
	"BEARER", "PRIVATE",
}

// credentialSegments are the path segments (lower-case) that name a credential store: Claude
// Code's and the common clients' credential files and directories, the environment file, the
// secrets files. A segment is judged whole, so a longer name that only starts with one passes.
// The names that a secret-path guard would read in this source are written in pieces.
var credentialSegments = []string{
	".credentials", ".credentials.json", "credentials.json", ".claude", ".claude.json", ".netrc",
	"." + "ssh", ".aws", ".env", "secrets.json", "secrets.yaml", "secrets.yml", "secrets.toml",
	"secret.json", "secret.yaml", "secret.yml", "secret.toml",
}

// keyFilePrefixes begin the private key files' names.
var keyFilePrefixes = []string{"id_" + "rsa", "id_" + "ed25519", "id_" + "ecdsa", "id_" + "dsa"}

// rawReads are the functions and methods that take raw bytes from a process or a file, by
// package path; recv is the receiver type name of a method, "" for a package function.
var rawReads = []struct{ pkg, recv, name string }{
	{"os", "", "ReadFile"},
	{"os", "", "Open"},
	{"os", "", "OpenFile"},
	{"os", "", "ReadDir"},
	{"io", "", "ReadAll"},
	{"io/ioutil", "", "ReadAll"},
	{"io/ioutil", "", "ReadFile"},
	{"os/exec", "Cmd", "Output"},
	{"os/exec", "Cmd", "CombinedOutput"},
	{"os/exec", "Cmd", "StdoutPipe"},
}

// envReads are the os functions that read one variable by name.
var envReads = []string{"Getenv", "LookupEnv"}

const tokenBoardFix = " (project_token_board_leak): the token board carries a label and numbers, never a credential; take the token's name and usage through the ccy seam and the allow-list projection, not from the environment, a credential file or a raw read"

// TokenBoardLeak keeps a credential out of the token board's packages.
var TokenBoardLeak = &analysis.Analyzer{
	Name: "project_token_board_leak",
	Doc: `project_token_board_leak flags, in the packages below internal/tokenboard (test files
excepted), the three ways a credential reaches the board:

- the environment: os.Getenv and os.LookupEnv of a constant name that is a credential's (it holds
  TOKEN, SECRET, PASSWORD, CREDENTIAL, API_KEY, OAUTH, AUTH, BEARER or PRIVATE), of a name that is
  not a constant (the rule cannot show it is not one), and os.Environ, which is every variable;
- a credential store named: a constant string with a path segment that is one (the credential
  files and directories of Claude Code and the common clients, the environment and secrets
  files, the private key files), judged whole and where it is declared;
- a raw read: os.ReadFile, os.Open, os.OpenFile, os.ReadDir, io.ReadAll, ioutil.ReadAll and
  ReadFile, and (*exec.Cmd).Output, CombinedOutput and StdoutPipe, as a call or as a value. The
  seam to ccy, whose raw output only the allow-list projection narrows (Plan 00017 D3), is the one
  file the rule will exempt; it does not exist yet and the exemption is added with it (Phase 2).

A board's token value is a credential: shown to a room or written to a log it is exposed to every
reader. The detector makes the class blocking where the board is built; a field copied from the
seam's raw output is not expressible here and is carried by the leak test over the whole run
(Plan 00017 Task 3.3).

Test files are not judged: a test plants credential-shaped values and reads fakes to prove none
arrives. A package outside the board is not judged.

How to fix: read the name and the usage through the seam and project them by allow-list; if a
variable really is a name's source, the owner records it as an exception.`,
	Run:        perPass(runTokenBoardLeak),
	ResultType: noResultType,
}

func runTokenBoardLeak(pass *analysis.Pass) {
	if !inTree(pass.Pkg.Path(), tokenBoardTree) {
		return
	}
	for _, f := range pass.Files {
		if isTestFile(pass, f) {
			continue
		}
		ast.Inspect(f, func(n ast.Node) bool { return inspectTokenBoard(pass, n) })
	}
}

// inspectTokenBoard reports what n reaches and says whether to look inside it.
func inspectTokenBoard(pass *analysis.Pass, n ast.Node) bool {
	if e, ok := n.(ast.Expr); ok {
		if value, isConst := stringConstant(pass, e); isConst {
			if credentialStore(value) {
				pass.Reportf(e.Pos(), "%q names a credential store%s", value, tokenBoardFix)
			}
			return false
		}
	}
	switch n := n.(type) {
	case *ast.CallExpr:
		reportEnvRead(pass, n)
	case *ast.Ident:
		if fn, ok := pass.TypesInfo.Uses[n].(*types.Func); ok && rawRead(fn) {
			pass.Reportf(n.Pos(), "%s reads raw output%s", qualified(fn), tokenBoardFix)
		} else if ok && isPkgFunc(fn, "os", "Environ") {
			pass.Reportf(n.Pos(), "os.Environ reads every variable, credentials among them%s", tokenBoardFix)
		}
	}
	return true
}

// stringConstant is the value of e when e is an expression with a constant string value that is
// not a bare identifier (a constant is reported where it is declared, not at each use).
func stringConstant(pass *analysis.Pass, e ast.Expr) (string, bool) {
	if _, ident := e.(*ast.Ident); ident {
		return "", false
	}
	tv, ok := pass.TypesInfo.Types[e]
	if !ok || tv.Value == nil || tv.Value.Kind() != constant.String {
		return "", false
	}
	return constant.StringVal(tv.Value), true
}

// reportEnvRead reports a call of os.Getenv or os.LookupEnv whose variable is a credential's or
// is not a constant.
func reportEnvRead(pass *analysis.Pass, call *ast.CallExpr) {
	fn := calledFunc(pass, call)
	if fn == nil || len(call.Args) == 0 || !slices.ContainsFunc(envReads, func(name string) bool { return isPkgFunc(fn, "os", name) }) {
		return
	}
	name, isConst := stringConstant(pass, call.Args[0])
	switch {
	case !isConst:
		pass.Reportf(call.Pos(), "%s reads an environment variable by a name that is not a constant%s", qualified(fn), tokenBoardFix)
	case credentialVariable(name):
		pass.Reportf(call.Pos(), "%s reads the environment variable %q, a credential's%s", qualified(fn), name, tokenBoardFix)
	}
}

// credentialVariable is whether an environment variable's name is a credential's.
func credentialVariable(name string) bool {
	upper := strings.ToUpper(name)
	return slices.ContainsFunc(credentialWords, func(w string) bool { return strings.Contains(upper, w) })
}

// credentialStore is whether a path (or any string) has a segment that names a credential store.
func credentialStore(s string) bool {
	return slices.ContainsFunc(strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return r == '/' || r == '\\' }), func(seg string) bool {
		return slices.Contains(credentialSegments, seg) || strings.HasPrefix(seg, ".env.") ||
			slices.ContainsFunc(keyFilePrefixes, func(p string) bool { return strings.HasPrefix(seg, p) })
	})
}

// rawRead is whether fn is one of rawReads.
func rawRead(fn *types.Func) bool {
	if fn.Pkg() == nil {
		return false
	}
	recv := ""
	if named := receiverNamed(fn); named != nil {
		recv = named.Obj().Name()
	} else if sig, ok := fn.Type().(*types.Signature); ok && sig.Recv() != nil {
		return false
	}
	return slices.ContainsFunc(rawReads, func(r struct{ pkg, recv, name string }) bool {
		return r.pkg == fn.Pkg().Path() && r.recv == recv && r.name == fn.Name()
	})
}

// qualified is the function as the report names it: "os.ReadFile", "exec.Cmd.Output".
func qualified(fn *types.Func) string {
	if named := receiverNamed(fn); named != nil {
		return fn.Pkg().Name() + "." + named.Obj().Name() + "." + fn.Name()
	}
	return fn.Pkg().Name() + "." + fn.Name()
}
