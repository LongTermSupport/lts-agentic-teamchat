package rules

import (
	"path/filepath"
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

// statfs(2) counts a filesystem's blocks in units of its fragment size, Frsize; Bsize is only the
// preferred size of an I/O. The fixtures read Bsize through the unix and syscall structs, however
// the value travels on (a conversion, a variable, a call's argument, a test's literal), and read
// Frsize and the counts beside them, which are clean; a package outside teamchat is not judged.
func TestStatfsBlockSize(t *testing.T) {
	root := filepath.Join(analysistest.TestData(), "statfsblocksize")
	analysistest.Run(t, root, StatfsBlockSize, "fix/internal/badstatfs", "fix/internal/goodstatfs", "other/outsidestatfs")
}
