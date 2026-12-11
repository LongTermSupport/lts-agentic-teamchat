// Package report is a package of the token board: no file of it is exempt from the raw-read rule
// until the ccy seam exists (Plan 00017 Phase 2, which adds the one exempt file with its fixture).
package report

import "os"

// Raw reads a file raw.
func Raw() ([]byte, error) {
	return os.ReadFile("usage.json") // want `os.ReadFile reads raw output`
}

// Env reads a credential variable.
func Env() string {
	return os.Getenv("SESSION_TOKEN") // want `reads the environment variable "SESSION_TOKEN"`
}
