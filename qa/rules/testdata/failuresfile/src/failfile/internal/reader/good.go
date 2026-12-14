package reader

import "failfile/paths"

// Store is the store's own path, which this rule does not guard.
func Store(s paths.Seat) string { return s.Store() }

// The failures.jsonl file is only mentioned in this comment, and "failures" alone is no file name.
const Word = "failures"

// Other is another file name.
const Other = "store.json"
