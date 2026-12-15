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

// tokenBoardLibrary is the one package of the tree the rule does not judge: leakcheck, the
// detector's own library, whose pattern data (the credential stores' names) is what the rule
// would flag. It reads nothing and holds no credential. A package below it, or one whose name
// only starts with it, is judged.
const tokenBoardLibrary = "internal/tokenboard/leakcheck"

// tokenBoardSeam is the one file whose raw reads the rule exempts: the seat's read of the per-seat
// usage snapshot ccy places (Plan 00017 D3). Only the raw-read clause is lifted; the environment
// and credential-store clauses still judge it.
const tokenBoardSeam = "internal/tokenboard/report/snapshot.go"

// envFilePrefix begins the names of an environment file's variants, and pathSeparators are the
// characters a path is cut at: its own, white space, and the quotes, signs and brackets a name
// sits between in a line of text. Both are leakcheck's, which a test there pins equal to these.
const (
	envFilePrefix  = ".env."
	pathSeparators = "/\\\"'`=:,;()[]{}<>~ \t\r\n"
)

// credentialWords are the parts of an environment variable's name that make it a credential's:
// compared upper-case, as a substring. AUTH is not among them (it is inside GIT_AUTHOR_NAME): a
// part of the name that is AUTH whole is judged in credentialVariable.
var credentialWords = []string{
	"TOKEN", "SECRET", "PASSWORD", "PASSWD", "PASSPHRASE", "CREDENTIAL", "APIKEY", "API_KEY", "ACCESS_KEY",
	"OAUTH", "AUTHORIZATION", "BEARER", "PRIVATE", "COOKIE", "SSH_KEY", "SESSION_KEY", "AUTHKEY", "DATABASE_URL",
}

// credentialSegments are the path segments (lower-case) that name a credential store: Claude
// Code's and the common clients' credential files and directories, the environment file, the
// secrets files. A segment is judged whole, so a longer name that only starts with one passes.
// The names that a secret-path guard would read in this source are written in pieces. The list is
// the same as leakcheck's, which a test in internal/tokenboard/leakcheck pins equal to this one.
var credentialSegments = []string{
	".credentials", ".credentials.json", "credentials.json", ".claude", ".claude.json", ".netrc",
	"." + "ssh", ".aws", ".env", ".npmrc", ".pgpass", ".git-credentials",
	"secrets.json", "secrets.yaml", "secrets.yml", "secrets.toml", "secrets.env",
	"secret.json", "secret.yaml", "secret.yml", "secret.toml", "secret.env",
}

// keyFilePrefixes begin the private key files' names.
var keyFilePrefixes = []string{"id_" + "rsa", "id_" + "ed25519", "id_" + "ecdsa", "id_" + "dsa"}

// credentialSuffixes end a file name that holds a key or certificate.
var credentialSuffixes = []string{".pem"}

// readRow names a function or method by package path; recv is the receiver type name of a
// method, "" for a package function.
type readRow struct{ pkg, recv, name string }

// rawReads are the functions and methods that take raw bytes from a process or a file.
var rawReads = []readRow{
	{"os", "", "ReadFile"},
	{"os", "", "Open"},
	{"os", "", "OpenFile"},
	{"os", "", "ReadDir"},
	{"os", "File", "Read"},
	{"io", "", "ReadAll"},
	{"io", "", "Copy"},
	{"io/fs", "", "ReadFile"},
	{"io/fs", "", "ReadDir"},
	{"io/ioutil", "", "ReadAll"},
	{"io/ioutil", "", "ReadFile"},
	{"os/exec", "Cmd", "Output"},
	{"os/exec", "Cmd", "CombinedOutput"},
	{"os/exec", "Cmd", "StdoutPipe"},
	{"os/exec", "Cmd", "StderrPipe"},
	{"os/exec", "Cmd", "Run"},
	{"os/exec", "Cmd", "Start"},
}

// wholeEnvReads are the functions that read variables the rule cannot name: every one, or any
// the string it is given names.
var wholeEnvReads = []readRow{
	{"os", "", "Environ"},
	{"os", "", "ExpandEnv"},
	{"os", "", "Expand"},
	{"syscall", "", "Environ"},
}

// namedEnvReads are the functions that read one variable, the call's first argument.
var namedEnvReads = []readRow{
	{"os", "", "Getenv"},
	{"os", "", "LookupEnv"},
	{"syscall", "", "Getenv"},
}

const tokenBoardFix = " (project_token_board_leak): the token board carries a label and numbers, never a credential; take the token's name and usage through the ccy seam and the allow-list projection, not from the environment, a credential file or a raw read"

// TokenBoardLeak keeps a credential out of the token board's packages.
var TokenBoardLeak = &analysis.Analyzer{
	Name: "project_token_board_leak",
	Doc: `project_token_board_leak flags, in the packages below internal/tokenboard (test files
excepted), the three ways a credential reaches the board:

- the environment: os.Getenv, os.LookupEnv and syscall.Getenv of a name, constant or named
  constant, that is a credential's (it holds TOKEN, SECRET, PASSWORD, PASSPHRASE, CREDENTIAL,
  API_KEY, ACCESS_KEY, OAUTH, AUTHORIZATION, BEARER, PRIVATE or COOKIE, or a part that is AUTH),
  of a name that is not a constant (the rule cannot show it is not one), and os.Environ,
  os.ExpandEnv, os.Expand and syscall.Environ, which read variables the rule cannot name;
- a credential store named: a constant string with a path segment that is one (the credential
  files and directories of Claude Code and the common clients, the environment and secrets
  files, the private key files, a .pem file), judged whole and where it is declared;
- a raw read: os.ReadFile, Open, OpenFile and ReadDir, (*os.File).Read, io.ReadAll and Copy,
  fs.ReadFile and ReadDir, ioutil.ReadAll and ReadFile, and (*exec.Cmd).Output, CombinedOutput,
  StdoutPipe, StderrPipe, Run and Start (a process's output reaches a Stdout it is given), as a
  call or as a value. The seam to ccy, whose raw output only the allow-list projection narrows
  (Plan 00017 D3), is the one file exempt from this clause:
  internal/tokenboard/report/snapshot.go, the seat's read of the per-seat usage snapshot. The
  environment and credential-store clauses still judge it.

A board's token value is a credential: shown to a room or written to a log it is exposed to every
reader. The detector makes the class blocking where the board is built. What it cannot express: a
field or string conversion that copies a raw ccy output into the report (any value is a string
once read); that clause is carried by the leak test over the whole run (Plan 00017 Task 3.3), and
by leakcheck on every string the board emits.

Not caught: a read through a reader the board is handed (bufio over os.Stdin, an io.Reader
parameter), a Stdin of a process, and a read by reflection or cgo.

The one package not judged is internal/tokenboard/leakcheck, the detector's own library: its
pattern data names the credential stores the rule looks for, and judging it would flag the
detector's definition. A package below it or beside it with a similar name is judged.

Test files are not judged: a test plants credential-shaped values and reads fakes to prove none
arrives. A package outside the board is not judged.

How to fix: read the name and the usage through the seam and project them by allow-list; if a
variable really is a name's source, the owner records it as an exception.`,
	Run:        perPass(runTokenBoardLeak),
	ResultType: noResultType,
}

func runTokenBoardLeak(pass *analysis.Pass) {
	if !inTree(pass.Pkg.Path(), tokenBoardTree) || ownedBy(pass.Pkg.Path(), tokenBoardLibrary) {
		return
	}
	for _, f := range pass.Files {
		if isTestFile(pass, f) {
			continue
		}
		seam := inFile(pass, f, tokenBoardSeam)
		ast.Inspect(f, func(n ast.Node) bool { return inspectTokenBoard(pass, n, seam) })
	}
}

// inspectTokenBoard reports what n reaches and says whether to look inside it; seam is whether
// the file is the ccy seam, whose raw reads are not reported.
func inspectTokenBoard(pass *analysis.Pass, n ast.Node, seam bool) bool {
	switch n := n.(type) {
	case *ast.CallExpr:
		reportEnvRead(pass, n)
	case *ast.Ident:
		reportRead(pass, n, seam)
	case ast.Expr:
		return !reportStore(pass, n)
	}
	return true
}

// reportStore reports e when it is a constant expression naming a credential store, and says
// whether e is a constant expression (its parts are then not judged again). A constant is
// reported where it is declared, not at each use, so a bare identifier is not judged.
func reportStore(pass *analysis.Pass, e ast.Expr) bool {
	if _, ident := e.(*ast.Ident); ident {
		return false
	}
	value, isConst := stringConstant(pass, e)
	if isConst && credentialStore(value) {
		pass.Reportf(e.Pos(), "%q names a credential store%s", value, tokenBoardFix)
	}
	return isConst
}

// reportRead reports id when it is a use of a raw read (unless in the seam) or of a
// whole-environment read.
func reportRead(pass *analysis.Pass, id *ast.Ident, seam bool) {
	fn, ok := pass.TypesInfo.Uses[id].(*types.Func)
	if !ok {
		return
	}
	switch {
	case matchRow(fn, rawReads):
		if seam {
			return
		}
		pass.Reportf(id.Pos(), "%s reads raw output%s", qualified(fn), tokenBoardFix)
	case matchRow(fn, wholeEnvReads):
		pass.Reportf(id.Pos(), "%s reads variables the rule cannot name%s", qualified(fn), tokenBoardFix)
	}
}

// stringConstant is the value of e when e is an expression with a constant string value, a named
// constant included.
func stringConstant(pass *analysis.Pass, e ast.Expr) (string, bool) {
	tv, ok := pass.TypesInfo.Types[e]
	if !ok || tv.Value == nil || tv.Value.Kind() != constant.String {
		return "", false
	}
	return constant.StringVal(tv.Value), true
}

// reportEnvRead reports a call of a named-variable read whose variable is a credential's or is
// not a constant.
func reportEnvRead(pass *analysis.Pass, call *ast.CallExpr) {
	fn := calledFunc(pass, call)
	if fn == nil || len(call.Args) == 0 || !matchRow(fn, namedEnvReads) {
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
	return slices.ContainsFunc(credentialWords, func(w string) bool { return strings.Contains(upper, w) }) ||
		slices.Contains(strings.Split(upper, "_"), "AUTH")
}

// credentialStore is whether a path (or any string) has a segment that names a credential store.
func credentialStore(s string) bool {
	return slices.ContainsFunc(strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return strings.ContainsRune(pathSeparators, r) }), func(seg string) bool {
		return slices.Contains(credentialSegments, seg) || strings.HasPrefix(seg, envFilePrefix) ||
			slices.ContainsFunc(keyFilePrefixes, func(p string) bool { return strings.HasPrefix(seg, p) }) ||
			slices.ContainsFunc(credentialSuffixes, func(p string) bool { return strings.HasSuffix(seg, p) })
	})
}

// matchRow is whether fn is one of the rows.
func matchRow(fn *types.Func, rows []readRow) bool {
	if fn.Pkg() == nil {
		return false
	}
	recv := ""
	if named := receiverNamed(fn); named != nil {
		recv = named.Obj().Name()
	} else if sig, ok := fn.Type().(*types.Signature); ok && sig.Recv() != nil {
		return false
	}
	return slices.Contains(rows, readRow{fn.Pkg().Path(), recv, fn.Name()})
}

// qualified is the function as the report names it: "os.ReadFile", "exec.Cmd.Output".
func qualified(fn *types.Func) string {
	if named := receiverNamed(fn); named != nil {
		return fn.Pkg().Name() + "." + named.Obj().Name() + "." + fn.Name()
	}
	return fn.Pkg().Name() + "." + fn.Name()
}
