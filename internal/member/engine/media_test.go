package engine

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/exits"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/records"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/wire"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// mediaAsk is what the fake team's Media was asked.
type mediaAsk struct {
	id        string
	room, out *string
}

func (f *fakeTeam) Media(_ context.Context, id string, room, out *string) (records.Media, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.mediaAsked = mediaAsk{id: id, room: room, out: out}
	f.mediaCalls++
	return f.media, f.mediaErr
}

func TestMediaResolvesItsTeamAndAsksIt(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops, dev := tid(t, "ops"), tid(t, "dev")
	w.held(ops)
	f := w.held(dev)
	w.persist(dev, humanItem(dev, 5, 5, "x"))
	room, out := proto.PurposeMain, "/tmp/photo.png"
	f.mu.Lock()
	f.media = records.Media{Team: dev, ID: evID(5), Path: out, SHA256: strings.Repeat("ab", 32), Size: 3}
	f.mu.Unlock()
	// The store that knows the event id names the team.
	d, rec := w.serve(t.Context(), wire.OpMedia, wire.MediaArgs{ID: evID(5), Room: &room, Out: &out})
	if d != (wire.Done{}) || rec.kinds() != "media" || rec.flushes != 1 {
		t.Fatalf("media = %+v %s", d, rec.kinds())
	}
	f.mu.Lock()
	asked := f.mediaAsked
	f.mu.Unlock()
	if asked.id != evID(5) || asked.room == nil || *asked.room != room || asked.out == nil || *asked.out != out {
		t.Errorf("the team was asked %+v", asked)
	}
	// Two teams and no clue is a usage error.
	if d := w.done(wire.OpMedia, wire.MediaArgs{ID: evID(6)}); d.Exit != int(exits.ExitUsage) {
		t.Fatalf("media of an unknown id = %+v", d)
	}
	other := tid(t, "qa")
	if d := w.done(wire.OpMedia, wire.MediaArgs{Team: &other, ID: evID(5)}); d.Exit != int(exits.ExitUsage) {
		t.Fatalf("media --team of a team not held = %+v", d)
	}
}

func TestMediaAnswersItsFailuresAsTheTeamGaveThem(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	dev := tid(t, "dev")
	f := w.held(dev)
	for name, c := range map[string]struct {
		err  error
		code string
	}{
		"deadline":  {context.DeadlineExceeded, exits.CodeTimedOut},
		"not found": {exits.New(exits.CodeNotFound, &dev, "no event {}", exits.Name("x")), exits.CodeNotFound},
		"untrusted": {exits.New(exits.CodeUntrusted, &dev, "not authentic {}", exits.Name("x")), exits.CodeUntrusted},
		"too large": {exits.New(exits.CodeSize, &dev, "too large {}", exits.Name("x")), exits.CodeSize},
		"other":     {errors.New("x"), exits.CodeInternal},
	} {
		f.mu.Lock()
		f.mediaErr = c.err
		f.mu.Unlock()
		if d := w.done(wire.OpMedia, wire.MediaArgs{Team: &dev, ID: evID(5)}); d.Error == nil || d.Error.Code != c.code {
			t.Errorf("%s: media = %+v, want code %s", name, d, c.code)
		}
	}
}

func TestMediaOnAClosedConnectionIsInternal(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	dev := tid(t, "dev")
	w.held(dev)
	for name, out := range map[string]*recorder{"record": {err: errors.New("x")}, "flush": {flushErr: errors.New("x")}} {
		raw := []byte(`{"team":"dev","id":"` + evID(5) + `","room":null,"out":null}`)
		if d := w.e.Serve(t.Context(), wire.Request{Op: wire.OpMedia, Args: raw}, out); d.Exit != 1 {
			t.Fatalf("%s: media on a closed connection = %+v", name, d)
		}
	}
	if d := w.e.Serve(t.Context(), wire.Request{Op: wire.OpMedia, Args: []byte(`{"nope":1}`)}, &recorder{}); d.Error == nil || d.Error.Code != exits.CodeSchema {
		t.Fatalf("media with bad arguments = %+v", d)
	}
}
