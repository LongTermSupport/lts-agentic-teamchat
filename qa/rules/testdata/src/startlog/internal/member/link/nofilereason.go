package link

// want +1 `the //startpath:out-file marker has no reason`
//startpath:out-file

// fileWithoutReason is judged: the file marker has no reason, so it declares nothing out.
func (l *link) fileWithoutReason() {
	if err := l.adopt(); err != nil {
		l.logf("link: adopt: %v", err) // want `an error of the start path is only logged`
	}
}
