package report

import (
	"errors"
	"fmt"
	"io"
	"os"
)

// SnapshotEnv names the environment variable that holds the path of the per-seat usage snapshot
// ccy places in the seat. Its name carries no credential word, and the value is a path, never a
// credential.
const SnapshotEnv = "TEAMCHAT_USAGE_SNAPSHOT"

// MaxSnapshotBytes is the most of the snapshot that is read; a larger file is refused.
const MaxSnapshotBytes = 8192

var (
	// ErrNoSource says there is no snapshot to read: the variable is unset or the file is not
	// placed.
	ErrNoSource = errors.New("no usage snapshot is placed")
	// ErrTooLarge says the snapshot is over MaxSnapshotBytes.
	ErrTooLarge = errors.New("the usage snapshot is over the size cap")
)

// Source is where the snapshot's bytes come from.
type Source interface {
	Read() ([]byte, error)
}

// FileSource reads the snapshot file at Path. It is the seat's one read: the ccy seam, the one file
// the token-board leak rule exempts from its raw-read clause (Plan 00017 Task 2.2).
type FileSource struct{ Path string }

// Read is the file's bytes, ErrNoSource when it does not exist, ErrTooLarge when it is over
// MaxSnapshotBytes.
func (s FileSource) Read() ([]byte, error) {
	f, err := os.Open(s.Path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrNoSource
	}
	if err != nil {
		return nil, fmt.Errorf("open the usage snapshot: %w", err)
	}
	data, readErr := io.ReadAll(io.LimitReader(f, MaxSnapshotBytes+1))
	closeErr := f.Close()
	if readErr != nil {
		return nil, fmt.Errorf("read the usage snapshot: %w", readErr)
	}
	if closeErr != nil {
		return nil, fmt.Errorf("close the usage snapshot: %w", closeErr)
	}
	if len(data) > MaxSnapshotBytes {
		return nil, ErrTooLarge
	}
	return data, nil
}

// noSource is the source of a seat with no snapshot path.
type noSource struct{}

func (noSource) Read() ([]byte, error) { return nil, ErrNoSource }

// SourceFromEnv is the file named by SnapshotEnv, or a source that says there is none when the
// variable is unset or empty. getenv is os.Getenv in the command and a fake in a test.
func SourceFromEnv(getenv func(string) string) Source {
	path := getenv(SnapshotEnv)
	if path == "" {
		return noSource{}
	}
	return FileSource{Path: path}
}
