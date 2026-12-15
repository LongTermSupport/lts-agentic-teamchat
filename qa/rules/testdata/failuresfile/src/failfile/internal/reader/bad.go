// Package reader reads the record file itself, which only the failures package may.
package reader

import "failfile/paths"

// Direct asks the seat for the record file.
func Direct(s paths.Seat) string {
	return s.Failures() // want `the failed delivery record file is named outside`
}

// AsValue takes the method as a value.
func AsValue(s paths.Seat) func() string {
	return s.Failures // want `the failed delivery record file is named outside`
}

// Name spells the file.
const Name = "failures.jsonl" // want `the failed delivery record file is named outside`

// Joined builds its path in place.
func Joined(dir string) string {
	return dir + "/failures.jsonl" // want `the failed delivery record file is named outside`
}
