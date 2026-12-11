// Package elsewhere is in the module but outside the token board: the rule does not judge it.
package elsewhere

import "os"

// Token reads a credential variable and a raw file, as a package outside the board may.
func Token() ([]byte, string, error) {
	b, err := os.ReadFile("x")
	return b, os.Getenv("FORGE_TOKEN"), err
}
