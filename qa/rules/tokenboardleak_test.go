package rules

import (
	"go/importer"
	"go/token"
	"go/types"
	"slices"
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

// The token board's packages (internal/tokenboard/...) carry a label and numbers and never a
// credential. The fixtures are the ways a credential could be reached there (a credential
// variable by name, by a named constant or by a name the rule cannot see, the whole environment,
// a credential store named, a raw read of a process's output or a file, one line for each row of
// the tables) and the clean forms beside them; a test file and a package outside the board
// complete the picture.
func TestTokenBoardLeak(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), TokenBoardLeak,
		"fix/internal/tokenboard/bad", "fix/internal/tokenboard/good", "fix/internal/tokenboard/report",
		"fix/internal/tokenboard/leakcheck", "fix/internal/tokenboard/leakcheck/sub",
		"fix/internal/tokenboard/leakchecker", "fix/internal/elsewhere")
}

func TestCredentialVariable(t *testing.T) {
	for name, want := range map[string]bool{
		"CCY_OAUTH_TOKEN": true, "api_key": true, "GH_PASSWORD": true, "MY_SECRET": true,
		"AUTH_HEADER": true, "PRIVATE_KEY": true, "GPG_PASSPHRASE": true, "AWS_ACCESS_KEY_ID": true,
		"SESSION_COOKIE": true, "AUTHORIZATION": true, "GIT_AUTHOR_NAME": false, "AUTHORITY": false,
		"SSH_KEY": true, "SESSION_KEY": true, "AUTHKEY": true, "DATABASE_URL": true,
		"SSH_CONFIG": false, "SESSION_ID": false, "KEYBOARD": false, "HOME_KEYS_DIR": false,
		"HOME_DIR": false, "PATH": false, "": false,
	} {
		if got := credentialVariable(name); got != want {
			t.Errorf("credentialVariable(%q) = %v, want %v", name, got, want)
		}
	}
}

func TestCredentialStoreName(t *testing.T) {
	for s, want := range map[string]bool{
		"/home/u/.claude/x": true, "a/.netrc": true, ".env": true, ".env.local": true, "x/.AWS/y": true,
		"id_" + "ed25519": true, "secrets.json": true, "x/.env.production.local": true, "/h/.claude": true,
		"secret.json": true, "server.pem": true, "a/.npmrc": true,
		"cp .env /tmp": true, "--file=.npmrc": true, "`.claude`": true, "<.env>": true, "{.netrc}": true,
		"envelope/.envelope": false, "credentials-policy": false, "token-A": false, "": false,
	} {
		if got := credentialStore(s); got != want {
			t.Errorf("credentialStore(%q) = %v, want %v", s, got, want)
		}
	}
}

// Every row of the tables names a function or method that exists in the package it names, so a
// wrong path or a renamed function leaves no row that silently matches nothing.
func TestTableRowsExist(t *testing.T) {
	imp := importer.ForCompiler(token.NewFileSet(), "source", nil)
	for _, r := range slices.Concat(rawReads, wholeEnvReads, namedEnvReads) {
		pkg, err := imp.Import(r.pkg)
		if err != nil {
			t.Errorf("row %+v: %v", r, err)
			continue
		}
		if r.recv == "" {
			if _, ok := pkg.Scope().Lookup(r.name).(*types.Func); !ok {
				t.Errorf("row %+v: %s has no function %s", r, r.pkg, r.name)
			}
			continue
		}
		recv := pkg.Scope().Lookup(r.recv)
		if recv == nil {
			t.Errorf("row %+v: %s has no type %s", r, r.pkg, r.recv)
			continue
		}
		if types.NewMethodSet(types.NewPointer(recv.Type())).Lookup(pkg, r.name) == nil {
			t.Errorf("row %+v: %s.%s has no method %s", r, r.pkg, r.recv, r.name)
		}
	}
}
