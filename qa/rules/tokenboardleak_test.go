package rules

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

// The token board's packages (internal/tokenboard/...) carry a label and numbers and never a
// credential. The fixtures are the ways a credential could be reached there (a credential
// variable by name or by a name the rule cannot see, the whole environment, a credential store
// named, a raw read of a process's output or a file) and the clean forms beside them; a test file
// and a package outside the board complete the picture.
func TestTokenBoardLeak(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), TokenBoardLeak,
		"fix/internal/tokenboard/bad", "fix/internal/tokenboard/good", "fix/internal/tokenboard/report",
		"fix/internal/elsewhere")
}

func TestCredentialVariable(t *testing.T) {
	for name, want := range map[string]bool{
		"CCY_OAUTH_TOKEN": true, "api_key": true, "GH_PASSWORD": true, "MY_SECRET": true,
		"AUTH_HEADER": true, "PRIVATE_KEY": true, "HOME_DIR": false, "PATH": false, "": false,
	} {
		if got := credentialVariable(name); got != want {
			t.Errorf("credentialVariable(%q) = %v, want %v", name, got, want)
		}
	}
}

func TestCredentialStoreName(t *testing.T) {
	for s, want := range map[string]bool{
		"/home/u/.claude/x": true, "a/.netrc": true, ".env": true, ".env.local": true, "x/.AWS/y": true,
		"id_" + "ed25519": true, "secrets.json": true,
		"envelope/.envelope": false, "credentials-policy": false, "token-A": false, "": false,
	} {
		if got := credentialStore(s); got != want {
			t.Errorf("credentialStore(%q) = %v, want %v", s, got, want)
		}
	}
}
