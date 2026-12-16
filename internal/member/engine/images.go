package engine

import (
	"context"
	"errors"
	"time"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/exits"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// imageWait bounds the images of one delivery together: an image not fetched within it is told as
// failed, never held back and never dropped without a word (issue 151).
const imageWait = 30 * time.Second

// imageWant is a human's image post to fetch for a delivery.
type imageWant struct{ id, room string }

// imageOutcome is what became of an image post's fetch: the path of the file, or the proto.Image*
// reason it was refused. Exactly one is set.
type imageOutcome struct{ path, refused string }

// imageRefusal is the closed reason (proto.Image*) for a media fetch that failed with err, from
// its exit, so an entry never carries the failure's own words.
func imageRefusal(err error) string {
	e, ok := errors.AsType[*exits.Error](err)
	if !ok {
		return proto.ImageFailed
	}
	switch e.Code {
	case exits.CodeSize:
		return proto.ImageTooBig
	case exits.CodeSchema:
		return proto.ImageNotImage
	case exits.CodeNotFound:
		return proto.ImageGone
	}
	return proto.ImageFailed
}

// fetchImages fetches, through the team's own media call, each human image post of j (those its
// look found, and the restored ones its re-fetch has just judged), one after another within
// imageWait. It runs off the state goroutine, being network work; prepare stores what it returns.
func (e *Engine) fetchImages(ctx context.Context, j *job, got map[key]fetched) map[string]imageOutcome {
	wants := append([]imageWant(nil), j.images...)
	for _, p := range j.items {
		if f, ok := got[key{j.id, p.ID}]; ok && f.err == nil && f.v.Human.Image && !j.known[p.ID] {
			wants = append(wants, imageWant{id: p.ID, room: p.Room})
		}
	}
	out := make(map[string]imageOutcome, len(wants))
	if len(wants) == 0 {
		return out
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stop := e.cfg.Clock.AfterFunc(imageWait, cancel)
	defer stop()
	for _, w := range wants {
		room := w.room
		m, err := j.tm.Media(ctx, w.id, &room, nil)
		if err != nil {
			e.logf("team %s: the image of %s was not fetched: %v", j.id, w.id, err)
			out[w.id] = imageOutcome{refused: imageRefusal(err)}
			continue
		}
		out[w.id] = imageOutcome{path: m.Path}
	}
	return out
}
