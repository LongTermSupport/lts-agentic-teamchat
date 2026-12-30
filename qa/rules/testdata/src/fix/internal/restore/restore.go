// Package restore stands in for internal/restore, which carries a whole record from a backup into
// a roster file and so copies the acting coordinator with the rest.
package restore

import "fix/internal/apply"

// Merge copies the record's coordinator fields from the current file.
func Merge(current, backup apply.RosterFile) apply.RosterFile {
	var r apply.RosterFile
	r.Coordinator, r.CoordinatorWanted = current.Coordinator, current.CoordinatorWanted
	if backup.Rev > current.Rev {
		r.Coordinator = backup.Coordinator
	}
	return r
}
