// Package apply stands in for internal/apply: the roster file and the functions that may write its
// acting coordinator.
package apply

// RosterFile is the roster file's record of who acts as coordinator now.
type RosterFile struct {
	Coordinator       string
	CoordinatorWanted string
	Returning         bool
	StandingFor       string
	Rev               int
}

// setReturning is the one function that writes the returning marker.
func (r *run) setReturning(on bool) { r.f.Returning = on }

type run struct{ f RosterFile }

// assignActing is the one function that assigns the acting coordinator.
func (r *run) assignActing(want string) {
	r.f.Coordinator = want
	r.f.CoordinatorWanted = ""
	r.f.StandingFor = ""
}

// DecodeRosterFile reads the record from its file.
func DecodeRosterFile(coordinator string) RosterFile {
	var f RosterFile
	f.Coordinator = coordinator
	return RosterFile{Coordinator: coordinator, Rev: f.Rev}
}

// roles is a second assigner.
func (r *run) roles(want string) {
	r.f.Coordinator = "" // want `the roster's acting coordinator written outside the one function that assigns it \(project_acting_coordinator_write\)`
	r.f.Coordinator, r.f.Rev = want, 1 // want `the roster's acting coordinator written outside the one function that assigns it \(project_acting_coordinator_write\)`
	r.f.CoordinatorWanted = want // want `the roster's acting coordinator written outside the one function that assigns it \(project_acting_coordinator_write\)`
	r.f.StandingFor = want       // want `the roster's acting coordinator written outside the one function that assigns it \(project_acting_coordinator_write\)`
	r.f.Returning = true         // want `the roster's acting coordinator written outside the one function that assigns it \(project_acting_coordinator_write\)`
}

// marked builds a record with the marker set, which is a write too.
func marked() RosterFile {
	return RosterFile{Returning: true} // want `the roster's acting coordinator written outside the one function that assigns it \(project_acting_coordinator_write\)`
}

// fresh builds a record naming a coordinator, which is a write too.
func fresh(want string) RosterFile {
	return RosterFile{Coordinator: want} // want `the roster's acting coordinator written outside the one function that assigns it \(project_acting_coordinator_write\)`
}

// read only reads it, and a copy of the other fields is not a write of it.
func (r *run) read() (string, RosterFile) {
	return r.f.Coordinator, RosterFile{Rev: r.f.Rev}
}
