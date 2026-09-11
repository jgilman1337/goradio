package stream

import (
	"io"
	"strconv"
	"strings"

	"github.com/jgilman1337/goradio/pkg/ffmpeg"
)

const (
	// DefaultIcyMetaInt is the Icecast metadata interval in audio bytes.
	// ICY clients send Icy-MetaData: 1 and expect a metadata block after
	// this many body bytes that are not themselves metadata.
	DefaultIcyMetaInt = 16000
	// icyBlockUnit is the Icecast metadata padding quantum. The length
	// byte is a count of these 16-byte units, not a raw string length.
	icyBlockUnit = 16
)

// icyWriter inserts Icecast metadata blocks into an audio byte stream at a
// fixed interval so Icy-MetaData: 1 clients can demux StreamTitle.
type icyWriter struct {
	// dst is the HTTP response body (or test buffer) that receives framed
	// audio plus metadata records.
	dst io.Writer
	// interval is the number of audio bytes between metadata blocks.
	interval int
	// count is audio bytes written since the last metadata block.
	count int
	// last is the payload of the previous metadata block so unchanged
	// titles can be sent as a cheap 0-length record.
	last string
	// current returns the StreamTitle payload to insert at the next
	// interval. It is called under the HTTPStream lock by the caller.
	current func() string
}

// newICYWriter wraps dst with ICY framing. A non-positive interval uses
// DefaultIcyMetaInt. A nil current callback is treated as an empty title.
func newICYWriter(dst io.Writer, interval int, current func() string) *icyWriter {
	if interval < 1 {
		interval = DefaultIcyMetaInt
	}
	if current == nil {
		// Missing callback is an empty title, not a panic on first Write.
		current = func() string { return "" }
	}
	return &icyWriter{dst: dst, interval: interval, current: current}
}

// Write copies audio to dst, inserting a metadata block whenever count
// reaches interval. Partial writes still update count so the next call
// stays aligned with Icy-Metaint.
func (w *icyWriter) Write(p []byte) (int, error) {
	written := 0
	for len(p) > 0 {
		room := w.interval - w.count
		if room <= 0 {
			// Interval already elapsed; emit metadata before more audio.
			if err := w.writeMeta(); err != nil {
				return written, err
			}
			room = w.interval
		}
		n := len(p)
		if n > room {
			// Only write up to the next metadata boundary this pass.
			n = room
		}
		nw, err := w.dst.Write(p[:n])
		written += nw
		w.count += nw
		if err != nil {
			// Partial audio is still counted so the next Write stays aligned.
			return written, err
		}
		p = p[n:]
		if w.count >= w.interval {
			if err := w.writeMeta(); err != nil {
				return written, err
			}
		}
	}
	return written, nil
}

// writeMeta emits a padded StreamTitle record, or a single 0x00 if the
// title has not changed since the last block.
func (w *icyWriter) writeMeta() error {
	payload := w.current()
	var block []byte
	if payload == w.last {
		// Unchanged title is a 0-length block so ICY clients stay in sync
		// without re-parsing StreamTitle.
		block = []byte{0}
	} else {
		block = encodeICYBlock(payload)
		w.last = payload
	}
	w.count = 0
	_, err := w.dst.Write(block)
	return err
}

// FormatICYStreamTitle builds an Icecast in-band metadata payload.
// Empty artist/title produce an empty string, which is sent as a 0-length
// metadata block (a single 0x00 byte).
func FormatICYStreamTitle(artist, title string) string {
	name := NowPlayingTitle(artist, title)
	name = strings.ReplaceAll(name, "'", "")
	if name == "" {
		return ""
	}
	return "StreamTitle='" + name + "';"
}

// FormatICYMetadata builds an ICY payload containing all listener-facing
// metadata fields so clients using the existing ICY callback can display the
// same track information as Opus metadata.
func FormatICYMetadata(source *ffmpeg.Metadata, positionMS int64) string {
	if source == nil {
		return ""
	}

	fields := map[string]any{}
	if title := NowPlayingTitle(source.Artist, source.Title); title != "" {
		fields["StreamTitle"] = title
	}
	if source.Title != "" {
		fields["TITLE"] = source.Title
	}
	if source.Artist != "" {
		fields["ARTIST"] = source.Artist
	}
	if source.Album != "" {
		fields["ALBUM"] = source.Album
	}
	if source.Genre != "" {
		fields["GENRE"] = source.Genre
	}
	if source.Year > 0 {
		fields["DATE"] = source.Year
	}
	if source.TrackNumber > 0 {
		fields["TRACKNUMBER"] = source.TrackNumber
	}
	if source.Filename != "" {
		fields["FILENAME"] = source.Filename
	}
	if source.Path != "" {
		fields["PATH"] = source.Path
	}
	if source.Artwork != nil {
		fields["ARTWORK_MIME_TYPE"] = source.Artwork.MimeType
		fields["ARTWORK_WIDTH"] = source.Artwork.Width
		fields["ARTWORK_HEIGHT"] = source.Artwork.Height
		fields["ARTWORK_SIZE"] = len(source.Artwork.Data)
	}
	if duration := source.PlayableDuration(); duration > 0 {
		milliseconds := duration.Milliseconds()
		fields["TLEN"] = milliseconds
		fields["DURATION_MS"] = milliseconds
	}
	if positionMS >= 0 {
		fields["POSITION_MS"] = positionMS
	}
	if len(fields) == 0 {
		return ""
	}

	parts := make([]string, 0, len(fields))
	for key, value := range fields {
		parts = append(parts, key+"='"+escapeICYValue(value)+"'")
	}
	return strings.Join(parts, ";") + ";"
}

// escapeICYValue converts a metadata value to a safe ICY quoted value.
func escapeICYValue(value any) string {
	return strings.ReplaceAll(strings.TrimSpace(toICYString(value)), "'", "")
}

// toICYString converts supported metadata values to their ICY text form.
func toICYString(value any) string {
	switch typed := value.(type) {
	case int:
		return strconv.Itoa(typed)
	case int64:
		return strconv.FormatInt(typed, 10)
	case string:
		return typed
	default:
		return ""
	}
}

// NowPlayingTitle is the Icecast/SHOUTcast display string "Artist - Title".
func NowPlayingTitle(artist, title string) string {
	name := strings.TrimSpace(title)
	artist = strings.TrimSpace(artist)
	if artist != "" && name != "" {
		return artist + " - " + name
	}
	if name != "" {
		return name
	}
	return artist
}

// encodeICYBlock packs a metadata string into the Icecast length-prefixed
// 16-byte padded record. A nil or empty payload is a single 0x00 byte.
func encodeICYBlock(payload string) []byte {
	if payload == "" {
		return []byte{0}
	}
	raw := []byte(payload)
	n := (len(raw) + icyBlockUnit - 1) / icyBlockUnit
	if n > 255 {
		raw = raw[:255*icyBlockUnit]
		n = 255
	}
	block := make([]byte, 1+n*icyBlockUnit)
	block[0] = byte(n)
	copy(block[1:], raw)
	return block
}
