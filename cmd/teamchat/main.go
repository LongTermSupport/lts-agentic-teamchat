// Command teamchat is the member binary of the agent-team bus v2 (Plan 00209, B 2.2). The
// command line is member/cli.
package main

import (
	"io"
	"os"

	"github.com/LongTermSupport/lts-agentic-go-kit/term"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/wiring"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/cli"
)

// SourceDigest is the binary's source digest, set at build time with
// -ldflags "-X main.SourceDigest=<digest>"; `--version` and `version` refuse to answer without it.
// Both builders give it the ccy image's source digest (files/var/local/claude-yolo/image-source-digest),
// so two builds of one teamchat source print one digest.
var SourceDigest string

// Version is the release tag (v<major>.<minor>.<patch>), set by the release build with
// -ldflags "-X main.Version=<tag>"; `--version` prints it before the digest, and "devel" when a
// build set none.
var Version string

func main() {
	os.Exit(int(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr, SourceDigest)))
}

// verbs are the verbs built outside cli (n3c-D5).
var verbs = wiring.Verbs()

func run(args []string, stdin io.Reader, stdout, stderr io.Writer, digest string) term.ExitCode {
	return cli.Run(cli.Env{
		Args: args, Stdin: stdin, Stdout: stdout, Stderr: stderr, Digest: digest, Version: Version,
		Getenv: os.Getenv, Verbs: verbs, IsTerminal: term.FileIsTerminal,
	})
}
