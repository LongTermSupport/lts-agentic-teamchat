// Package report is a package of the token board: no file of it is exempt from the raw-read rule
// but the ccy seam, snapshot.go (Plan 00017 Task 2.2).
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
