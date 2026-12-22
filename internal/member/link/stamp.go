package link

//startpath:out-file after the start: a hook's peer chain and request server, the /proc reading, the keeper's pidfd, the log stamp and the command's wiring, which answer a request or return an error to their caller

import (
	"bytes"
	"io"
	"sync"
	"time"
)

// wallClock is the wall time in milliseconds.
type wallClock interface{ WallMS() int64 }

// stampedLog puts the wall time, in UTC to the second, at the start of every line written
// through it, so link.log can be cut by time.
type stampedLog struct {
	mu     sync.Mutex
	out    io.Writer
	clock  wallClock
	inLine bool
}

// stamped is out with each of its lines stamped by clock.
func stamped(out io.Writer, clock wallClock) io.Writer {
	return &stampedLog{out: out, clock: clock}
}

// Write stamps each line that starts in p, once, and returns len(p) when out took it all; a
// failed write is returned, never hidden.
func (s *stampedLog) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	total := len(p)
	stamp := time.UnixMilli(s.clock.WallMS()).UTC().Format(time.RFC3339) + " "
	var buf bytes.Buffer
	inLine := s.inLine
	for rest := p; len(rest) > 0; {
		if !inLine {
			buf.WriteString(stamp)
		}
		line := rest
		if i := bytes.IndexByte(rest, '\n'); i >= 0 {
			line = rest[:i+1]
		}
		buf.Write(line)
		inLine = line[len(line)-1] != '\n'
		rest = rest[len(line):]
	}
	if _, err := s.out.Write(buf.Bytes()); err != nil {
		return 0, err
	}
	s.inLine = inLine
	return total, nil
}
