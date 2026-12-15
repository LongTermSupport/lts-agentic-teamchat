// Package paths names the seat's files, the failed delivery record's among them: exempt.
package paths

// Seat is a seat directory.
type Seat struct{ dir string }

// Failures is the failed delivery record's file.
func (s Seat) Failures() string { return s.dir + "/failures.jsonl" }

// Store is the seat's store.
func (s Seat) Store() string { return s.dir + "/store.json" }
