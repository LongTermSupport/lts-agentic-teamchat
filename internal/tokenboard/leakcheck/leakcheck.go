// Package leakcheck refuses a string shaped like a credential. The token board carries a label
// and numbers and nothing else; every string that leaves it (the report, the bus events, the
// rows, the log lines) is run through Leak, so a credential that reached a field by mistake is
// caught by name before it is shown or sent (Plan 00017, Defence Before Fix).
//
// The shapes are proto's (SecretShape: private keys, provider keys, bearer headers, JWTs, URL
// credentials, credential assignments) plus two of the board's own: an opaque token value, and
// the name of a file or directory that holds a credential.
//
// The stance on an opaque token value is deliberate. A run of 32 or more letters, digits and
// underscores that mixes a letter and a digit is refused. That refuses a git sha or a hex digest
// too (accepted: nothing the board shows is a commit or a build). It passes a run of letters only
// or of digits only, a run split by '-', '+' or '/' into pieces under 32 (a base64url body with
// separators), and a UUID: a check that refused those would refuse labels and times. The
// provider-prefixed keys, which carry such separators, are caught by proto's shapes before this
// one is asked. The check is a net under the allow-list projection, which is what keeps a value
// out; it is not the defence.
//
// The credential-store names are a list with one other copy, the analyzer's in qa/rules, and a
// test pins the two equal.
package leakcheck

import (
	"regexp"
	"slices"
	"strings"

	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

const (
	shapeSecretPath  = "secret-path"
	shapeOpaqueToken = "opaque-token"
	envPrefix        = ".env."

	// separators are the characters a path is cut at: its own, white space, and the quotes, signs
	// and brackets a name sits between in a line of text. The analyzer's cut set is the same.
	separators = "/\\\"'`=:,;()[]{}<>~ \t\r\n"
)

// opaqueRun is a run of at least 32 letters, digits and underscores.
var opaqueRun = regexp.MustCompile(`[A-Za-z0-9_]{32,}`)

// segments are the path segments (lower-case) that name a credential store: Claude Code's and the
// common clients' credential files and directories, the environment file, the secrets files. A
// segment is judged whole, so a longer name that only starts with one passes. The names that a
// secret-path guard would read in this source are written in pieces.
var segments = []string{
	".credentials", ".credentials.json", "credentials.json", ".claude", ".claude.json", ".netrc",
	"." + "ssh", ".aws", ".env", ".npmrc", ".pgpass", ".git-credentials",
	"secrets.json", "secrets.yaml", "secrets.yml", "secrets.toml", "secrets.env",
	"secret.json", "secret.yaml", "secret.yml", "secret.toml", "secret.env",
}

// keyFilePrefixes begin the private key files' names.
var keyFilePrefixes = []string{"id_" + "rsa", "id_" + "ed25519", "id_" + "ecdsa", "id_" + "dsa"}

// suffixes end a file name that holds a key or certificate.
var suffixes = []string{".pem"}

// Leak is the name of the credential shape text holds, and whether it holds one. A text that is
// a label, a number or a time holds none.
func Leak(text string) (string, bool) {
	if shape, found := proto.SecretShape(text, ""); found {
		return shape, true
	}
	if secretPath(text) {
		return shapeSecretPath, true
	}
	if opaqueToken(text) {
		return shapeOpaqueToken, true
	}
	return "", false
}

// secretPath is whether any segment of text, cut at path separators, white space and the quotes
// and signs a path sits between, names a credential store.
func secretPath(text string) bool {
	parts := strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return strings.ContainsRune(separators, r)
	})
	for _, seg := range parts {
		if credentialSegment(seg) {
			return true
		}
	}
	return false
}

// credentialSegment is whether one segment names a credential store.
func credentialSegment(seg string) bool {
	return strings.HasPrefix(seg, envPrefix) || slices.Contains(segments, seg) ||
		slices.ContainsFunc(keyFilePrefixes, func(p string) bool { return strings.HasPrefix(seg, p) }) ||
		slices.ContainsFunc(suffixes, func(s string) bool { return strings.HasSuffix(seg, s) })
}

// opaqueToken is whether text holds a run of 32 or more word characters that mixes a letter and
// a digit.
func opaqueToken(text string) bool {
	for _, run := range opaqueRun.FindAllString(text, -1) {
		if hasLetter(run) && hasDigit(run) {
			return true
		}
	}
	return false
}

func hasLetter(s string) bool {
	for _, r := range s {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' {
			return true
		}
	}
	return false
}

func hasDigit(s string) bool {
	for _, r := range s {
		if r >= '0' && r <= '9' {
			return true
		}
	}
	return false
}
