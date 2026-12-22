package link

// strayBody has a marker inside its body, where nothing reads it.
func (l *link) strayBody() {
	//startpath:out inside a body // want `the marker .* is malformed or stands where it is not read`
	l.n = 1
}

// strayMisspelt has a marker whose kind is misspelt, so nothing reads it.
//
//startpath:ouut the kind is misspelt // want `the marker .* is malformed or stands where it is not read`
func (l *link) strayMisspelt() {
	l.n = 2
}

// strayType is a type: a function marker on it is read by nothing.
//
//startpath:out a type is no function // want `the marker .* is malformed or stands where it is not read`
type strayType struct{}

//startpath:out-file after the first declaration, so no file marker // want `the marker .* is malformed or stands where it is not read`

// strayFileKind has the file kind in a function's doc comment, where only the function kind is read.
//
//startpath:out-file a file kind in a doc comment // want `the marker .* is malformed or stands where it is not read`
func (l *link) strayFileKind() {
	l.n = 3
}

// reasonlessLogs is out with no reason and drops an error it logs: the marker is reported and the
// dropped error is flagged as well, the one never hiding the other.
//
//startpath:out
func (l *link) reasonlessLogs() { // want `reasonlessLogs: the //startpath:out marker has no reason`
	if err := l.adopt(); err != nil {
		l.logf("link: adopt: %v", err) // want `an error of the start path is only logged`
	}
}
