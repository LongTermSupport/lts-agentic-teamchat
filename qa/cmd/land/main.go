// Command land pushes a landing merge to a new branch, checks its required checks by its own sha
// and moves main to it.
//
//	land branch <sha> <branch>  create the ci/land-<topic> branch at the merge; a held name is refused
//	land check <sha> <branch>   read the verdict, push nothing
//	land push <sha> <branch>    the same reads, then push the sha to main
//
// Run from the repository root. LAND_REPO (owner/name) and LAND_REQUIRED (the actions-qa-ci
// configuration) override the defaults.
package main

import (
	"io"
	"os"

	"github.com/LongTermSupport/lts-agentic-teamchat/qa/land"
)

const (
	defaultRepo     = "LongTermSupport/lts-agentic-teamchat"
	defaultRequired = ".github/actions-qa-ci.yml"
)

func main() {
	os.Exit(run(os.Args[1:], os.Getenv, os.Stdout, os.Stderr))
}

func run(args []string, getenv func(string) string, stdout, stderr io.Writer) int {
	repo := repoOf(getenv)
	forge := &land.ExecForge{Repo: repo, URL: "https://github.com/" + repo + ".git", Run: land.ExecRunner}
	return land.Run(args, requiredOf(getenv), forge, stdout, stderr)
}

func repoOf(getenv func(string) string) string {
	if v := getenv("LAND_REPO"); v != "" {
		return v
	}
	return defaultRepo
}

func requiredOf(getenv func(string) string) string {
	if v := getenv("LAND_REQUIRED"); v != "" {
		return v
	}
	return defaultRequired
}
