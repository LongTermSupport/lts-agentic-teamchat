package link

// shutdown is not a start-path function: its errors are logged because nothing can act on them.
func (l *link) shutdown() {
	l.logErr("close the socket", l.setDesired())
	if err := l.adopt(); err != nil {
		l.logf("link: adopt: %v", err)
	}
}
