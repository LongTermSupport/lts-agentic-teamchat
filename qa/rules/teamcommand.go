package rules

import (
	"go/ast"
	"go/token"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/tools/go/analysis"
)

var (
	// teamCommandRe is a ccy-teams command a string names: its verb and the word after it.
	teamCommandRe = regexp.MustCompile(`\bccy-teams ([a-z][a-z-]*)(?: +([a-z][a-z-]*))?`)
	// teamCommands are the verbs of ccy-teams, the sibling repository's command, that teamchat's
	// text may name.
	teamCommands = []string{"apply", "approve", "restart", "seats", "shutdown"}
	// teamApprovals are what ccy-teams approves: a checkout's files and choices, never a team.
	teamApprovals = []string{"compose", "last-launch", "mounts"}
)

// TeamCommand keeps a message from naming a ccy-teams command that does not exist.
var TeamCommand = &analysis.Analyzer{
	Name: "project_team_command",
	Doc: `project_team_command flags, outside test files, a string literal that names a ccy-teams
command the command does not have: a verb other than ` + strings.Join(teamCommands, ", ") + `, or an
approve of anything but ` + strings.Join(teamApprovals, ", ") + ` (a team is not approved through
ccy-teams: teamchat-admin team approve does that). A user who follows such a message gets an
unknown-command error in place of the way forward.

Not caught: a verb filled in by a value, a command split across two literals before its verb,
and text outside Go.

How to fix: name the command that does the job; a verb ccy-teams gains is added to this rule.`,
	Run:        perPass(runTeamCommand),
	ResultType: noResultType,
}

func runTeamCommand(pass *analysis.Pass) {
	if !inModule(pass.Pkg.Path()) {
		return
	}
	for _, f := range pass.Files {
		if isTestFile(pass, f) {
			continue
		}
		ast.Inspect(f, func(n ast.Node) bool {
			if lit, ok := n.(*ast.BasicLit); ok && lit.Kind == token.STRING {
				reportTeamCommands(pass, lit)
			}
			return true
		})
	}
}

func reportTeamCommands(pass *analysis.Pass, lit *ast.BasicLit) {
	text, err := strconv.Unquote(lit.Value)
	if err != nil {
		pass.Reportf(lit.Pos(), "a string literal that cannot be read (project_team_command): %v", err)
		return
	}
	for _, m := range teamCommandRe.FindAllStringSubmatch(text, -1) {
		verb, next := m[1], m[2]
		switch {
		case !slices.Contains(teamCommands, verb):
			pass.Reportf(lit.Pos(), "ccy-teams has no command %s (project_team_command): name the command that does the job", verb)
		case verb == "approve" && !slices.Contains(teamApprovals, next):
			pass.Reportf(lit.Pos(), "no ccy-teams command approves that (project_team_command): ccy-teams approves %s, and teamchat-admin team approve approves a team", strings.Join(teamApprovals, ", "))
		}
	}
}
