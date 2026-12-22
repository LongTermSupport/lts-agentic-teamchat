//go:build !busfailpoints

package engine

//startpath:out-file the engine's work once a team is held (delivery, sends, status, questions, reports, the state goroutine): not the add of a team, whose errors are returned to the verb that asked

// hitPoint is the engine's failpoint, compiled to nothing without the busfailpoints tag.
func hitPoint(point) {}
