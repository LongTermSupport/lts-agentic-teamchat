package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestTheCommandRefusesBadUsage(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run([]string{"frobnicate"}, func(string) string { return "" }, &out, &errOut); code != 2 || !strings.Contains(errOut.String(), "usage:") {
		t.Fatalf("code %d err %q", code, errOut.String())
	}
}

func TestTheCommandReadsTheRequiredFileNamedByTheEnvironment(t *testing.T) {
	var out, errOut bytes.Buffer
	env := func(k string) string {
		if k == "LAND_REQUIRED" {
			return "/nonexistent/actions-qa-ci.yml"
		}
		return ""
	}
	if code := run([]string{"push", "abc", "ci/x"}, env, &out, &errOut); code != 1 || !strings.Contains(errOut.String(), "/nonexistent/actions-qa-ci.yml") {
		t.Fatalf("code %d err %q", code, errOut.String())
	}
}

func TestTheDefaultsNameThisRepositoryAndItsConfiguration(t *testing.T) {
	get := func(string) string { return "" }
	if repoOf(get) != "LongTermSupport/lts-agentic-teamchat" {
		t.Fatalf("default repo %q", repoOf(get))
	}
	if requiredOf(get) != ".github/actions-qa-ci.yml" {
		t.Fatalf("default required file %q", requiredOf(get))
	}
	set := func(k string) string { return map[string]string{"LAND_REPO": "o/r", "LAND_REQUIRED": "x.yml"}[k] }
	if repoOf(set) != "o/r" || requiredOf(set) != "x.yml" {
		t.Fatalf("overrides ignored: %q %q", repoOf(set), requiredOf(set))
	}
}
