package link

//startpath:out-file the end of the link: what it logs here has nowhere further to reach

func (l *link) endedLogs() {
	if err := l.adopt(); err != nil {
		l.logf("link: adopt: %v", err)
	}
}
