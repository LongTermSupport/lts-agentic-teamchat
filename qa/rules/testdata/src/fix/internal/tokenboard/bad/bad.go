// Package bad reaches a credential the ways a token-board package must not: a credential
// variable read from the environment, a credential store named, and a raw read of ccy's output
// or of a file outside the one seam.
package bad

import (
	"io"
	"os"
	"os/exec"
)

// Env reads credential variables, by name and by a name the rule cannot see.
func Env(name string) []string {
	a := os.Getenv("CCY_OAUTH_TOKEN")      // want `reads the environment variable "CCY_OAUTH_TOKEN"`
	b, found := os.LookupEnv("API_SECRET") // want `reads the environment variable "API_SECRET"`
	c := os.Getenv(name)                   // want `reads an environment variable by a name that is not a constant`
	if !found {
		return nil
	}
	return append(os.Environ(), a, b, c) // want `os.Environ reads variables the rule cannot name`
}

// Paths names credential stores.
const (
	Creds = "/home/u/.claude/" + ".credentials.json" // want `names a credential store`
	Key   = "~/." + "ss" + "h/" + "id_" + "rsa"      // want `names a credential store`
	Dir   = ".aws"                                   // want `names a credential store`
)

// Raw reads a process's output and a file outside the seam.
func Raw() ([]byte, error) {
	out, err := exec.Command("ccy").Output() // want `exec.Cmd.Output reads raw output`
	if err != nil {
		return nil, err
	}
	f, err := os.ReadFile("usage.json") // want `os.ReadFile reads raw output`
	if err != nil {
		return nil, err
	}
	r, err := os.Open("usage.json") // want `os.Open reads raw output`
	if err != nil {
		return nil, err
	}
	rest, err := io.ReadAll(r) // want `io.ReadAll reads raw output`
	if err != nil {
		return nil, err
	}
	return append(append(out, f...), rest...), nil
}

// AsValue takes a raw read without calling it.
var AsValue = os.ReadFile // want `os.ReadFile reads raw output`
