package report

import (
	"io"
	"os"
)

// Seam is the ccy seam: the one file of the board whose raw reads the rule exempts. The seam's
// raw reads are not reported; every other clause of the rule still judges it.
func Seam() ([]byte, error) {
	f, err := os.Open("usage.json")
	if err != nil {
		return nil, err
	}
	return io.ReadAll(f)
}

// SeamEnv reads a credential variable: the exemption is for raw reads only.
func SeamEnv() string {
	return os.Getenv("SESSION_TOKEN") // want `reads the environment variable "SESSION_TOKEN"`
}

// SeamEnviron reads variables the rule cannot name.
func SeamEnviron() []string {
	return os.Environ() // want `os.Environ reads variables the rule cannot name`
}

// SeamStore names a credential store.
func SeamStore() string {
	return "/home/u/." + "claude/x" // want `names a credential store`
}
