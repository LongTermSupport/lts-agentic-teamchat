package keeper

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/agent"
)

// A trusted read refuses a file for a cause it names: the kind of file, the owner, the mode's
// wrong bits or the size, and a file free of all of them reads.
func TestATrustedReadNamesWhyItRefusesAFile(t *testing.T) {
	dir := t.TempDir()
	write := func(name string, mode os.FileMode, data string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(path, mode); err != nil {
			t.Fatal(err)
		}
		return path
	}
	for name, tc := range map[string]struct {
		mode os.FileMode
		data string
		why  string
	}{
		"group writable":       {mode: 0o664, data: "{}", why: "mode 0664 has group write set"},
		"other writable":       {mode: 0o646, data: "{}", why: "mode 0646 has other write set"},
		"group and other":      {mode: 0o666, data: "{}", why: "mode 0666 has group and other write set"},
		"over its cap":         {mode: 0o644, data: "{}   ", why: "over its size cap"},
		"readable by everyone": {mode: 0o644, data: "{}"},
		"private":              {mode: 0o600, data: "{}"},
	} {
		t.Run(name, func(t *testing.T) {
			path := write(strings.ReplaceAll(name, " ", "-"), tc.mode, tc.data)
			data, err := trustedRead(path, 4)
			if tc.why == "" {
				if err != nil || string(data) != "{}" {
					t.Fatalf("read %q, %v", data, err)
				}
				return
			}
			u, ok := errors.AsType[*agent.Untrusted](err)
			if !ok || u.Why != tc.why {
				t.Fatalf("err %v, want why %q", err, tc.why)
			}
		})
	}
	t.Run("not a regular file", func(t *testing.T) {
		u, ok := errors.AsType[*agent.Untrusted](func() error { _, err := trustedRead(dir, 4); return err }())
		if !ok || u.Why != "not a regular file" {
			t.Fatalf("a directory read as %+v", u)
		}
	})
}
