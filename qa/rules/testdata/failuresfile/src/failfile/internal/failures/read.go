// Package failures is the one reader and writer of the record file: exempt.
package failures

import "failfile/paths"

// Path is the file this package reads.
func Path(s paths.Seat) string { return s.Failures() }

// Name is the file's name as the package spells it.
const Name = "failures.jsonl"
