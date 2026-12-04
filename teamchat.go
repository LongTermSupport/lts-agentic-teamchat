// Package teamchat is the root package of the teamchat module, the v2 agent-team bus.
//
// The bus's code is being extracted from the fedora-desktop repository into this module
// (CLAUDE/Plan/00001-teamchat-extraction). Until it is imported, this package holds only what
// the module says about itself, so that every QA gate has a package to build, test and lint.
package teamchat

// modulePath is the module path go.mod declares; TestModulePathMatchesGoMod holds the two equal.
const modulePath = "github.com/LongTermSupport/lts-agentic-teamchat"

// ModulePath returns the module path this package is built from, the import path prefix of
// every package in the module.
func ModulePath() string {
	return modulePath
}
