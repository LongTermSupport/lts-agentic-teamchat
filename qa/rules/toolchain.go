package rules

import (
	"fmt"
	"strings"
)

// pinnedToolchain is the Go release go.mod's `toolchain` line names, and whether it names one.
func pinnedToolchain(gomod string) (string, bool) {
	for line := range strings.Lines(gomod) {
		if f := strings.Fields(line); len(f) == 2 && f[0] == "toolchain" {
			return f[1], true
		}
	}
	return "", false
}

// toolchainAdvice is the message of a gate that runs on a Go other than the pinned one: what runs,
// what is pinned, and the command that runs the gate on the pinned Go.
func toolchainAdvice(pinned, running string) string {
	return fmt.Sprintf("this gate runs on %s and go.mod pins %s; run it as: GOTOOLCHAIN=%s go -C qa tool go-qa --root .. run", running, pinned, pinned)
}
