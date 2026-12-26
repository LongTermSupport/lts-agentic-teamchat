package link

import (
	"errors"
	"fmt"
	"io/fs"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/homefs"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
)

// readVerdict is the keeper's verdict for this run, as the link posts it (Plan 00003 Task 3.3):
// state.ErrNoVerdict before the keeper has written one, and an error naming the file when it is there
// and cannot be read, so the link says it and posts nothing.
func readVerdict(root *homefs.Root, run paths.Run) (*state.Verdict, error) {
	v, err := state.Read(root, run.Verdict(), state.MaxVerdict, state.DecodeVerdict)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, state.ErrNoVerdict
	case err != nil:
		return nil, fmt.Errorf("link: %s: %w", run.Verdict(), err)
	}
	return &v, nil
}

// verdictSource is the link's source of the keeper's verdict, read from its run's directory.
func (l *link) verdictSource() (*state.Verdict, error) {
	return readVerdict(l.cfg.RunRoot, l.cfg.Layout.Run(l.cfg.Run))
}
