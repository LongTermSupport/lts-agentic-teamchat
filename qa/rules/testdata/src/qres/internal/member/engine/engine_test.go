package engine

import "qres/internal/member/records"

// A test builds a record as it expects it: not flagged.
func expected() records.Human { return records.Human{ID: "x"} }
