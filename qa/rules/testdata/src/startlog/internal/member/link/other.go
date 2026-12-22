package link

// shutdown is not a start-path function: its errors are logged because nothing can act on them.
//
//startpath:out the link's end, where an error has nowhere left to go
func (l *link) shutdown() {
	l.logErr("close the socket", l.setDesired())
	if err := l.adopt(); err != nil {
		l.logf("link: adopt: %v", err)
	}
}

// late is judged like any function of the package: nothing declares it out, so an error it only
// logs is flagged.
func (l *link) late() {
	if err := l.adopt(); err != nil {
		l.logf("link: adopt: %v", err) // want `an error of the start path is only logged`
	}
}

// pure has no error and no log call: nothing for the detector to find, so it needs no marker.
func (l *link) pure() int {
	return l.n + 1
}

// closeAll is out with no reason given: the marker is refused and the function is judged.
//
//startpath:out
func (l *link) closeAll() { // want `closeAll: the //startpath:out marker has no reason`
	l.n = 0
}
