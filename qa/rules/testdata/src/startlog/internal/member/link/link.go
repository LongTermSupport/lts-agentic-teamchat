// Package link stands for the link: its keeper dispatch is the start path, where an error that is
// only logged leaves a seat looking healthy.
package link

import (
	"errors"
	"fmt"
	"io"
	"log"
	"sync/atomic"

	"startlog/internal/member/hooktext"
)

// ExitCode is the link's exit code.
type ExitCode int

type link struct {
	n     int
	owed  atomic.Bool
	ptr   atomic.Pointer[int]
	kept  error
	Log   io.Writer
	state struct{ failed bool }
}

func (l *link) logf(format string, args ...any) {}

func (l *link) logErr(what string, err error) {}

func (l *link) setDesired() error { return errors.New("desired") }

func (l *link) adopt() error { return errors.New("adopt") }

func (l *link) settle() error { return nil }

func (l *link) sent() (bool, error) { return false, nil }

// dispatch is a start-path function: an error given straight to a logging call, or logged and
// nothing more, is flagged, whatever the helper that logs it and whatever shape the code has.
func (l *link) dispatch() bool {
	l.logErr("set the desired membership", l.setDesired()) // want `an error of the start path is only logged`
	if err := l.adopt(); err != nil {
		l.logf("link: adopt: %v", err) // want `an error of the start path is only logged`
	}
	err := l.settle()
	if err != nil {
		l.logf("link: settle: %v", err) // want `an error of the start path is only logged`
	}
	err = l.settle()
	l.logErr("settle again", err) // want `an error of the start path is only logged`
	if err := l.adopt(); err == nil {
		l.n++
	} else {
		l.logf("link: adopt: %v", err) // want `an error of the start path is only logged`
	}
	if err := l.adopt(); err != nil {
		fmt.Fprintf(l.Log, "link: adopt: %v\n", err) // want `an error of the start path is only logged`
	}
	if err := l.adopt(); err != nil {
		log.Printf("link: adopt: %v", err) // want `an error of the start path is only logged`
		return false
	}
	written, err := l.sent()
	if err != nil || !written {
		l.logErr("send", err) // want `an error of the start path is only logged`
		return false
	}
	return false
}

// add is a start-path function whose errors are acted on: returned, kept, counted, owed or shown.
func (l *link) add() error {
	if err := l.adopt(); err != nil {
		l.logf("link: adopt: %v", err)
		return err
	}
	if err := l.settle(); err != nil {
		l.logf("link: settle: %v", err)
		l.n++
	}
	if err := l.adopt(); err != nil {
		l.logErr("adopt", err)
		l.owed.Store(true)
		return nil
	}
	if err := l.adopt(); err != nil {
		l.logErr("adopt", err)
		l.kept = err
	}
	if err := l.adopt(); err != nil {
		l.logErr("adopt", err) // want `an error of the start path is only logged`
		l.ptr.Store(nil)
	}
	if err := l.adopt(); err != nil {
		l.logf("link: adopt: %v", err)
		l.state.failed = true
	}
	if err := l.settle(); err != nil {
		l.logf("link: settle: %v", err)
		return fmt.Errorf("settle: %w", err)
	}
	err := l.adopt()
	l.logErr("adopt", err)
	return errors.Join(err, l.settle())
}

// acts is a start-path function whose logged errors are acted on through the string they are
// logged as: the error is still the one returned or kept.
func (l *link) acts() error {
	if err := l.adopt(); err != nil {
		l.logf("link: adopt: %s", err.Error())
		return err
	}
	if err := l.adopt(); err != nil {
		l.logf("link: adopt: %s", fmt.Sprintf("adopt %v", err))
		l.owed.Store(true)
	}
	return nil
}

// unrelated is a start-path function whose logged errors are not acted on: a field set to
// something that has nothing to do with the error, another error returned, the error assigned to
// nothing, or the error logged as a string, clears nothing.
func (l *link) unrelated() error {
	if err := l.adopt(); err != nil {
		l.logf("link: adopt: %v", err) // want `an error of the start path is only logged`
		l.n = 1
	}
	if err := l.adopt(); err != nil {
		l.logf("link: adopt: %v", err) // want `an error of the start path is only logged`
		return errors.New("another")
	}
	if err := l.adopt(); err != nil {
		l.logf("link: adopt: %v", err) // want `an error of the start path is only logged`
		_ = err
	}
	if err := l.adopt(); err != nil {
		l.logf("link: adopt: %s", err.Error()) // want `an error of the start path is only logged`
	}
	if err := l.adopt(); err != nil {
		l.logf("link: adopt: %s", fmt.Sprintf("adopt %v", err)) // want `an error of the start path is only logged`
	}
	return nil
}

// end is the link ending: its end of the session's teams and its failure end the link, so an error
// logged beside them is acted on; the exit code returned does too.
func (l *link) end() (ExitCode, bool) {
	if err := l.adopt(); err != nil {
		l.logf("link: adopt: %v; the session ends", err)
		l.finish()
		return 0, true
	}
	if err := l.adopt(); err != nil {
		l.logf("link: adopt: %v", err)
		l.fail("adopt", err)
	}
	if err := l.adopt(); err != nil {
		l.logf("link: adopt: %v", err)
		return 78, false
	}
	return 0, false
}

func (l *link) finish() {}

func (l *link) fail(what string, err error) {}

// lines are told to the session: a line the session is shown is a failure surfaced, an empty answer
// is not.
func (l *link) lines() ([]string, hooktext.Answer) {
	var out []string
	if err := l.adopt(); err != nil {
		l.logf("link: adopt: %v", err)
		out = append(out, hooktext.Unread())
	}
	if err := l.settle(); err != nil {
		l.logf("link: settle: %v", err) // want `an error of the start path is only logged`
		return out, hooktext.Empty()
	}
	return out, hooktext.Answer{}
}

// note logs without an error: not an error passed over.
func (l *link) note() {
	l.logf("link: %d adds", l.n)
}
