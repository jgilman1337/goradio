package stream

import (
	"io"
	"strings"
)

const (
	// DefaultIcyMetaInt is the Icecast metadata interval in audio bytes.
	// ICY clients send Icy-MetaData: 1 and expect a metadata block after
	// this many body bytes that are not themselves metadata.
	DefaultIcyMetaInt = 16000
	icyBlockUnit      = 16
)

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

type icyWriter struct {
	dst      io.Writer
	interval int
	count    int
	last     string
	current  func() string
}

func newICYWriter(dst io.Writer, interval int, current func() string) *icyWriter {
	if interval < 1 {
		interval = DefaultIcyMetaInt
	}
	if current == nil {
		current = func() string { return "" }
	}
	return &icyWriter{dst: dst, interval: interval, current: current}
}

func (w *icyWriter) Write(p []byte) (int, error) {
	written := 0
	for len(p) > 0 {
		room := w.interval - w.count
		if room <= 0 {
			if err := w.writeMeta(); err != nil {
				return written, err
			}
			room = w.interval
		}
		n := len(p)
		if n > room {
			n = room
		}
		nw, err := w.dst.Write(p[:n])
		written += nw
		w.count += nw
		if err != nil {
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

func (w *icyWriter) writeMeta() error {
	payload := w.current()
	var block []byte
	if payload == w.last {
		block = []byte{0}
	} else {
		block = encodeICYBlock(payload)
		w.last = payload
	}
	w.count = 0
	_, err := w.dst.Write(block)
	return err
}
