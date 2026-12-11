// Package leakcheck refuses a string shaped like a credential. The token board carries a label
// and numbers and nothing else; every string that leaves it (the report, the bus events, the
// rows, the log lines) is run through Leak, so a credential that reached a field by mistake is
// caught by name before it is shown or sent (Plan 00017, Defence Before Fix).
//
// The shapes are proto's (SecretShape: private keys, provider keys, bearer headers, JWTs, URL
// credentials, credential assignments) plus two of the board's own: an opaque token value, and
// the name of a file or directory that holds a credential.
package leakcheck

import (
	"regexp"

	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

const (
	shapeSecretPath  = "secret-path"
	shapeOpaqueToken = "opaque-token"
)

// opaqueRun is a run of at least 32 letters, digits and underscores: the body of a token value
// that no provider prefix names. A UUID (its runs are at most 12) and a date pass; so does a run
// with no digit or no letter, which a word or a counter is.
var opaqueRun = regexp.MustCompile(`[A-Za-z0-9_]{32,}`)

// secretPath is a path segment that names a credential store, as a pattern and not as any one
// machine's path: the credential files of Claude Code and the common clients, the private key
// files, the environment and secrets files. The segment is bounded on both sides, so a longer
// name that merely starts with one (an envelope, a credentials policy) passes.
var secretPath = regexp.MustCompile(`(?i)(?:^|[/\\\s"'=:~])(?:` +
	`\.credentials(?:\.json)?|credentials\.json|\.claude\.json|\.netrc|\.ssh|\.aws/credentials|\.env(?:\.[a-z]+)?` +
	`|id_(?:rsa|ed25519|ecdsa|dsa)|secrets?\.(?:json|ya?ml|toml|env)` +
	`)(?:$|[/\\\s"'])`)

// Leak is the name of the credential shape text holds, and whether it holds one. A text that is
// a label, a number or a time holds none.
func Leak(text string) (string, bool) {
	if shape, found := proto.SecretShape(text, ""); found {
		return shape, true
	}
	if secretPath.MatchString(text) {
		return shapeSecretPath, true
	}
	if opaqueToken(text) {
		return shapeOpaqueToken, true
	}
	return "", false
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
