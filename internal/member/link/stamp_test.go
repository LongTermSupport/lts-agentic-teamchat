package link

import (
	"bytes"
	"testing"
)

// wallAt is a wall clock that reads the milliseconds it is given.
type wallAt struct{ ms int64 }

func (w *wallAt) WallMS() int64 { return w.ms }

// TestStampedLogPrefixesEachLine: every line link.log takes starts with the wall time it was
// written, in UTC to the second, so a stall can be cut out of the log by time.
func TestStampedLogPrefixesEachLine(t *testing.T) {
	var out bytes.Buffer
	w := &wallAt{ms: 1_700_000_000_000}
	log := stamped(&out, w)
	for _, p := range []string{"first\n", "second\nthird\n"} {
		if n, err := log.Write([]byte(p)); err != nil || n != len(p) {
			t.Fatalf("write %q: %d, %v", p, n, err)
		}
		w.ms += 1500
	}
	const want = "2023-11-14T22:13:20Z first\n2023-11-14T22:13:21Z second\n2023-11-14T22:13:21Z third\n"
	if got := out.String(); got != want {
		t.Errorf("log %q, want %q", got, want)
	}
}

// TestStampedLogStampsAPartialLineOnce: a line written in pieces carries one stamp, at its start.
func TestStampedLogStampsAPartialLineOnce(t *testing.T) {
	var out bytes.Buffer
	log := stamped(&out, &wallAt{ms: 1_700_000_000_000})
	for _, p := range []string{"half ", "of a line", "\n"} {
		if _, err := log.Write([]byte(p)); err != nil {
			t.Fatal(err)
		}
	}
	if got, want := out.String(), "2023-11-14T22:13:20Z half of a line\n"; got != want {
		t.Errorf("log %q, want %q", got, want)
	}
}

// TestStampedLogReportsTheInnerFailure: a write the log cannot take is returned, not hidden.
func TestStampedLogReportsTheInnerFailure(t *testing.T) {
	log := stamped(failing{}, &wallAt{})
	if _, err := log.Write([]byte("x\n")); err == nil {
		t.Error("a failed write returned no error")
	}
}

type failing struct{}

func (failing) Write([]byte) (int, error) { return 0, bytes.ErrTooLarge }
