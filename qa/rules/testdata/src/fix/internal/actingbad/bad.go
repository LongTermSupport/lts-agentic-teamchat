// Package actingbad writes the roster file's acting coordinator from outside internal/apply.
package actingbad

import "fix/internal/apply"

func Set(f *apply.RosterFile, handle string) {
	f.Coordinator = handle // want `the roster's acting coordinator written outside the one function that assigns it \(project_acting_coordinator_write\)`
}

func Literal(handle string) apply.RosterFile {
	return apply.RosterFile{CoordinatorWanted: handle} // want `the roster's acting coordinator written outside the one function that assigns it \(project_acting_coordinator_write\)`
}

func Mark(f *apply.RosterFile) {
	f.Returning = true // want `the roster's acting coordinator written outside the one function that assigns it \(project_acting_coordinator_write\)`
}

func StandFor(f *apply.RosterFile, handle string) {
	f.StandingFor = handle // want `the roster's acting coordinator written outside the one function that assigns it \(project_acting_coordinator_write\)`
}

// Reading it is fine.
func Read(f apply.RosterFile) string { return f.Coordinator }
