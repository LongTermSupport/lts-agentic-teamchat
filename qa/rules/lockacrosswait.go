package rules

import "golang.org/x/tools/go/analysis"

// LockAcrossWait forbids a test holding a lock across a wait. It is declared, and reports nothing
// yet: its fixtures and their test come first, and are red against this.
var LockAcrossWait = &analysis.Analyzer{
	Name:       "project_lock_across_wait",
	Doc:        `project_lock_across_wait is declared before it is written: it reports nothing yet.`,
	Run:        perPass(func(*analysis.Pass) {}),
	ResultType: noResultType,
}
