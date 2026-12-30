package teamsync

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/exits"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/records"
	"github.com/LongTermSupport/lts-agentic-teamchat/matrix"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

const (
	notMedia          exits.Template = "event {} is not a human's image, file, audio or video message, so there is no media to fetch"
	mediaEncrypted    exits.Template = "event {} carries an encrypted file; fetching encrypted media is unsupported"
	mediaNoURL        exits.Template = "event {} names no media to fetch: its content.url is missing or is not an mxc://<server>/<media id> URI"
	mediaGone         exits.Template = "the homeserver holds no media for event {}"
	mediaTooBig       exits.Template = "the media of event {} is over the {}-byte limit; nothing was kept"
	mediaSizeMismatch exits.Template = "the media of event {} is not the size its event declared; nothing was kept"
	mediaNotImage     exits.Template = "event {} says it is an image, but its bytes are not a png, jpeg, webp or gif; nothing was kept"
	mediaDirFailed    exits.Template = "the member's own media directory could not be made; tell a human"
	mediaOutRelative  exits.Template = "media --out {} is not an absolute path"
	mediaOutExists    exits.Template = "{} already exists, and media never overwrites a file: name another --out"
	mediaOutNoDir     exits.Template = "no file could be made at or in {}: its directory must exist and be writable"
)

// mediaDirectoryName is the member's own directory of fetched files, below its seat directory.
const mediaDirectoryName = "media"

// mediaLife is how long a file stays in the member's own media directory: the next fetch into the
// directory removes what is older (issue 151), so no image is kept for ever.
const mediaLife = 7 * 24 * time.Hour

// mediaTempPattern names the file a download is written to until it is whole.
const mediaTempPattern = ".media-*.part"

// mediaRef is what a media event's content says about its file: where it is, and the size and
// type the sender declared, which are the sender's word and are checked against nothing but the
// bytes that come (size) or never (mime).
type mediaRef struct {
	server, id string
	// size is the declared size in bytes, -1 when the event declared none that reads as one.
	size int64
	// mime is the declared type, nil when none reads as `type/subtype`.
	mime *string
	// image is whether the sender says it is an image: an image message, or an image type.
	image bool
}

// Media is the file of a human's media event, downloaded through the member's own token: the
// event is re-fetched and judged authentic as Verify does, its content.url must be an mxc URI, and
// the bytes are streamed to out (an absolute path that does not exist yet) or, for nil, to a file
// of this member's own media directory named from their SHA-256, so that no text of the sender is
// ever part of a path. A partial file is removed on any failure.
func (t *Team) Media(ctx context.Context, id string, room, out *string) (records.Media, error) {
	m, err := t.media(ctx, id, room, out)
	return m, t.verbErr(err)
}

func (t *Team) media(ctx context.Context, id string, room, out *string) (records.Media, error) {
	if out != nil && !filepath.IsAbs(*out) {
		return records.Media{}, exits.New(exits.CodeUsage, &t.cfg.Team, mediaOutRelative, exits.Said(*out))
	}
	c, pair, err := t.current()
	if err != nil {
		return records.Media{}, err
	}
	a := anchorsOf(t.cfg.Team, pair)
	r, err := t.rosterFor(ctx, c, a)
	if err != nil {
		return records.Media{}, err
	}
	f, err := t.findEvent(ctx, c, id, room, r, a)
	if err != nil {
		return records.Media{}, err
	}
	ref, err := t.refOf(f)
	if err != nil {
		return records.Media{}, err
	}
	if ref.size > matrix.MaxMediaBytes {
		return records.Media{}, t.mediaFailure(id, matrix.ErrTooLarge)
	}
	dst, err := t.mediaFileFor(out, ref)
	if err != nil {
		return records.Media{}, err
	}
	got, err := c.DownloadMedia(ctx, ref.server, ref.id, dst.f, matrix.MaxMediaBytes, ref.size)
	if err != nil {
		return records.Media{}, dst.discard(t.mediaFailure(id, err))
	}
	if err := t.typeByBytes(id, dst, &ref); err != nil {
		return records.Media{}, dst.discard(err)
	}
	path, err := t.placeMedia(dst, got.SHA256)
	if err != nil {
		return records.Media{}, err
	}
	return records.Media{Team: t.cfg.Team, ID: id, Path: path, SHA256: got.SHA256, Size: got.Size, Mime: ref.mime}, nil
}

// refOf reads f's content as a human's media message with its file at an mxc URI. Anything
// else is refused by name: a message that is not media, an encrypted file (unsupported), a url
// that is not `mxc://<server>/<media id>`.
func (t *Team) refOf(f found) (mediaRef, error) {
	v, err := proto.Parse(f.raw)
	if err != nil {
		return mediaRef{}, exits.New(exits.CodeUntrusted, &t.cfg.Team, notAuthentic, exits.Name(f.m.id))
	}
	content := member(v, "content")
	if f.m.kind != records.KindHuman || !proto.IsMediaType(str(content, "msgtype")) {
		return mediaRef{}, exits.New(exits.CodeSchema, &t.cfg.Team, notMedia, exits.Name(f.m.id))
	}
	if _, encrypted := content.Get("file"); encrypted {
		return mediaRef{}, exits.New(exits.CodeSchema, &t.cfg.Team, mediaEncrypted, exits.Name(f.m.id))
	}
	server, mediaID, err := matrix.ParseMXC(str(content, "url"))
	if err != nil {
		return mediaRef{}, exits.New(exits.CodeSchema, &t.cfg.Team, mediaNoURL, exits.Name(f.m.id))
	}
	ref := mediaRef{server: server, id: mediaID, size: -1}
	info := member(content, "info")
	if n, ok := info.Get("size"); ok && n.Kind() == proto.KindInt && n.Int() >= 0 {
		ref.size = n.Int()
	}
	if mime := str(info, "mimetype"); proto.IsMimeType(mime) {
		ref.mime = &mime
	}
	ref.image = str(content, "msgtype") == "m.image" || ref.mime != nil && strings.HasPrefix(*ref.mime, "image/")
	return ref, nil
}

// sniffLen is how many leading bytes judge an image's type.
const sniffLen = 512

// sniffImage is the type and extension of an image of an allowed type (png, jpeg, webp or gif) by
// its leading bytes alone, never by a declared type or a name.
func sniffImage(head []byte) (mime, ext string, ok bool) {
	switch mime = http.DetectContentType(head); mime {
	case "image/png":
		return mime, ".png", true
	case "image/jpeg":
		return mime, ".jpg", true
	case "image/gif":
		return mime, ".gif", true
	case "image/webp":
		return mime, ".webp", true
	}
	return "", "", false
}

// typeByBytes judges the downloaded file by its leading bytes: a file of an allowed image type
// is that type, with the extension of it, whatever the sender declared; a message that says it is
// an image and is not one is refused by name, so no such file is ever named as an image.
func (t *Team) typeByBytes(id string, dst *mediaFile, ref *mediaRef) error {
	head := make([]byte, sniffLen)
	n, err := dst.f.ReadAt(head, 0)
	if err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	mime, ext, ok := sniffImage(head[:n])
	switch {
	case ok:
		ref.mime, dst.ext = &mime, ext
	case ref.image:
		return exits.New(exits.CodeSchema, &t.cfg.Team, mediaNotImage, exits.Name(id))
	}
	return nil
}

// mediaFailure is a download's failure as the exit that names it; any other failure is as it was.
func (t *Team) mediaFailure(id string, err error) error {
	switch {
	case errors.Is(err, matrix.ErrNotFound):
		return exits.New(exits.CodeNotFound, &t.cfg.Team, mediaGone, exits.Name(id))
	case errors.Is(err, matrix.ErrTooLarge):
		return exits.New(exits.CodeSize, &t.cfg.Team, mediaTooBig, exits.Name(id), exits.Count(matrix.MaxMediaBytes))
	case errors.Is(err, matrix.ErrSizeMismatch):
		return exits.New(exits.CodeSchema, &t.cfg.Team, mediaSizeMismatch, exits.Name(id))
	}
	return err
}

// mediaFile is the file a download is written to: a temporary one beside its destination, which is
// put at the destination once the whole download is in.
type mediaFile struct {
	f *os.File
	// dir is the directory of both, dest the --out path or "" for the member's own directory, and
	// ext the extension a file of the member's own directory takes.
	dir, dest, ext string
	closed         bool
}

// mediaFileFor makes the temporary file of a download to out, or to the member's own media
// directory (made if it is not there) for nil. An --out that exists, or whose directory does not
// take a new file, is refused here, before any download.
func (t *Team) mediaFileFor(out *string, ref mediaRef) (*mediaFile, error) {
	dir, dest := filepath.Join(t.cfg.Seat.Dir(), mediaDirectoryName), ""
	if out != nil {
		dir, dest = filepath.Dir(*out), *out
		switch _, err := os.Lstat(dest); {
		case err == nil:
			return nil, exits.New(exits.CodeUsage, &t.cfg.Team, mediaOutExists, exits.Said(dest))
		case !errors.Is(err, fs.ErrNotExist):
			t.log.Printf("media: %s was not examined: %v", dest, err)
			return nil, exits.New(exits.CodeUsage, &t.cfg.Team, mediaOutNoDir, exits.Said(dest))
		}
	} else if err := t.cfg.Root.MkdirAll(dir); err != nil {
		t.log.Printf("media: the media directory %s was not made: %v", dir, err)
		return nil, exits.New(exits.CodeStore, &t.cfg.Team, mediaDirFailed)
	} else if err := t.pruneMedia(dir); err != nil {
		t.log.Printf("media: old files of %s were not removed: %v", dir, err)
		return nil, exits.New(exits.CodeStore, &t.cfg.Team, mediaDirFailed)
	}
	f, err := os.CreateTemp(dir, mediaTempPattern)
	if err != nil {
		t.log.Printf("media: no file was made in %s: %v", dir, err)
		return nil, exits.New(exits.CodeUsage, &t.cfg.Team, mediaOutNoDir, exits.Said(dir))
	}
	return &mediaFile{f: f, dir: dir, dest: dest, ext: mediaExtension(ref.mime)}, nil
}

// pruneMedia removes from dir, the member's own media directory, each regular file last changed
// more than mediaLife ago: a fetched file, or the partial one a download that never finished left.
// Every failure to examine or remove one is reported, joined; nothing else is touched.
func (t *Team) pruneMedia(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	cutoff := time.UnixMilli(t.cfg.Clock.WallMS()).Add(-mediaLife)
	var errs []error
	for _, e := range entries {
		if !e.Type().IsRegular() {
			continue
		}
		info, err := e.Info()
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if info.ModTime().Before(cutoff) {
			errs = append(errs, os.Remove(filepath.Join(dir, e.Name())))
		}
	}
	return errors.Join(errs...)
}

// discard closes and removes the partial file, and gives err with whatever closing or removing it
// failed with.
func (m *mediaFile) discard(err error) error {
	var closeErr error
	if !m.closed {
		m.closed = true
		closeErr = m.f.Close()
	}
	return errors.Join(err, closeErr, os.Remove(m.f.Name()))
}

// placeMedia closes the downloaded file and puts it at its destination, which is never an existing
// file: the member's own directory names it from sum (and a fixed extension of the declared type),
// and an --out is linked into place, which fails where a file appeared since it was checked.
func (t *Team) placeMedia(m *mediaFile, sum string) (string, error) {
	m.closed = true
	if err := m.f.Close(); err != nil {
		return "", m.discard(err)
	}
	if m.dest == "" {
		dest := filepath.Join(m.dir, sum+m.ext)
		if err := os.Rename(m.f.Name(), dest); err != nil {
			return "", m.discard(err)
		}
		return dest, nil
	}
	if err := os.Link(m.f.Name(), m.dest); err != nil {
		if errors.Is(err, fs.ErrExist) {
			err = exits.New(exits.CodeUsage, &t.cfg.Team, mediaOutExists, exits.Said(m.dest))
		}
		return "", m.discard(err)
	}
	if err := os.Remove(m.f.Name()); err != nil {
		return "", errors.Join(err, os.Remove(m.dest))
	}
	return m.dest, nil
}

// mediaExtension is the extension of a file that is not an image, by its declared type: a pdf, none
// for any other, so the name never holds text of the sender's. An image takes its extension from
// its bytes (typeByBytes).
func mediaExtension(mime *string) string {
	if mime != nil && *mime == "application/pdf" {
		return ".pdf"
	}
	return ""
}
