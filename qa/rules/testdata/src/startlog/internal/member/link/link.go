// Package link stands for the link: its keeper dispatch is the start path, where an error that is
// only logged leaves a seat looking healthy.
package link

import "errors"

type link struct{ n int }

func (l *link) logf(format string, args ...any) {}

func (l *link) logErr(what string, err error) {}

func (l *link) setDesired() error { return errors.New("desired") }

func (l *link) adopt() error { return errors.New("adopt") }

func (l *link) settle() error { return nil }

// dispatch is a start-path function: an error given straight to logErr, or logged and nothing
// more, is flagged.
func (l *link) dispatch() bool {
	l.logErr("set the desired membership", l.setDesired()) // want `an error of the start path is only logged`
	if err := l.adopt(); err != nil {                      // want `an error of the start path is only logged`
		l.logf("link: adopt: %v", err)
	}
	err := l.settle()
	if err != nil { // want `an error of the start path is only logged`
		l.logf("link: settle: %v", err)
	}
	return false
}

// add is a start-path function whose errors are acted on: returned, kept or retried.
func (l *link) add() error {
	if err := l.adopt(); err != nil {
		l.logf("link: adopt: %v", err)
		return err
	}
	if err := l.settle(); err != nil {
		l.logf("link: settle: %v", err)
		l.n++
	}
	return nil
}
