package rooms

import (
	"errors"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// Plan 00024: ReadMirror is what the health view and the mail accounts ask of a room: the mirror
// there, judged at a time by the homeserver's stamp and the bound, or the named reason it is not
// usable. A room that cannot be read is an error and never a verdict of fresh.
func TestReadMirrorJudgesTheRoomsMirrorByTheHomeserversStamp(t *testing.T) {
	w := commsWorld(t)
	ids := w.converged(t)
	now := fixedNow().UnixMilli()
	if err := WriteMirror(t.Context(), w.admin, w.team, ids, now); err != nil {
		t.Fatalf("WriteMirror: %v", err)
	}
	m, err := ReadMirror(t.Context(), w.admin, server, ids.MailOut, now, proto.MirrorBoundMS)
	if err != nil || m.Coordinator == "" {
		t.Fatalf("a fresh mirror read as %+v, %v", m, err)
	}
	if _, err = ReadMirror(t.Context(), w.admin, server, ids.MailOut, now+proto.MirrorBoundMS+1, proto.MirrorBoundMS); !errors.Is(err, proto.ErrStaleMirror) {
		t.Errorf("a mirror older than the bound read as %v, want stale", err)
	}
	if _, err = ReadMirror(t.Context(), w.admin, server, ids.Main, now, proto.MirrorBoundMS); !errors.Is(err, proto.ErrNoMirror) {
		t.Errorf("main, which holds none, read as %v, want absent", err)
	}
	if _, err = ReadMirror(t.Context(), w.admin, server, "!nosuchroomnosuchroomnosuchroomnosuchroomaaa", now, proto.MirrorBoundMS); err == nil ||
		errors.Is(err, proto.ErrNoMirror) || errors.Is(err, proto.ErrStaleMirror) {
		t.Errorf("a room that cannot be read gave %v, want its own error and not a verdict on the mirror", err)
	}
}
