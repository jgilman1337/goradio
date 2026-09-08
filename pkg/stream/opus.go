package stream

import (
	"bytes"
	"errors"
	"io"

	"github.com/mccoyst/ogg"
)

// OpusPreamble remembers Ogg Opus codec headers so a late HTTP listener can
// join a live station.
//
// FFmpeg already frames Opus as Ogg (`-f opus`, RFC 7845). Identification and
// comment pages (OpusHead / OpusTags) are written once at the start of that
// encode, then only audio pages follow. HTTPStream fans the same pipe out to
// whoever is connected now, so a listener who tunes in later never sees those
// first pages. An Ogg decoder will not start without them.
//
// That replay is Icecast's job, not the encoder's. FFmpeg has no option that
// re-emits BOS pages to each new client on a shared live pipe. This type
// keeps the header pages FFmpeg already wrote and SetPreamble prepends them.
//
// MP3 and AAC do not use this path: every FFmpeg frame already carries a
// sync header, so pass-through is enough.
type OpusPreamble struct {
	buf        []byte
	headers    []byte
	headerDone bool
	sawBOS     bool
	serial     uint32
	hasSerial  bool
}

// NewOpusPreamble returns an empty Opus header collector.
func NewOpusPreamble() *OpusPreamble {
	return &OpusPreamble{}
}

// Reset discards buffered input and header state. Call it when FFmpeg
// restarts, such as at a song boundary.
func (p *OpusPreamble) Reset() {
	p.buf = p.buf[:0]
	p.headers = nil
	p.headerDone = false
	p.sawBOS = false
	p.serial = 0
	p.hasSerial = false
}

// EndOfStream returns an Ogg EOS page for the current logical bitstream.
// Icecast-style players treat that as the end of the song before the next
// OpusHead/OpusTags. It uses the ogg encoder; there is no pulse if FFmpeg
// never produced a page with a serial number.
func (p *OpusPreamble) EndOfStream() []byte {
	if p == nil || !p.hasSerial {
		return nil
	}
	var buf bytes.Buffer
	if err := ogg.NewEncoder(p.serial, &buf).EncodeEOS(); err != nil {
		return nil
	}
	return buf.Bytes()
}

// Feed consumes Ogg bytes from FFmpeg and returns any newly completed codec
// headers plus the remaining audio pages. headers is nil when the preamble
// is unchanged. Incomplete trailing pages are held until a later Feed call.
func (p *OpusPreamble) Feed(b []byte) (headers, body []byte) {
	if len(b) > 0 {
		p.buf = append(p.buf, b...)
	}

	for len(p.buf) > 0 {
		in := &sliceReader{b: p.buf}
		page, err := ogg.NewDecoder(in).Decode()
		if isIncompleteOgg(err) {
			return headers, body
		}
		if err != nil {
			p.buf = p.buf[1:]
			continue
		}

		raw := append([]byte(nil), p.buf[:in.n]...)
		p.buf = p.buf[in.n:]
		p.serial = page.Serial
		p.hasSerial = true

		if page.Type&ogg.BOS != 0 && p.headerDone {
			if len(body) > 0 {
				p.buf = append(raw, p.buf...)
				return headers, body
			}
			p.headers = nil
			p.headerDone = false
			p.sawBOS = false
		}

		if !p.headerDone {
			if !p.sawBOS {
				if page.Type&ogg.BOS == 0 {
					continue
				}
				p.sawBOS = true
				p.headers = append(p.headers, raw...)
				continue
			}
			if page.Granule == 0 && page.Type&ogg.EOS == 0 {
				p.headers = append(p.headers, raw...)
				continue
			}
			p.headerDone = true
			p.headers = stripOpusEncoderTags(p.headers)
			headers = append([]byte(nil), p.headers...)
		}

		body = append(body, raw...)
	}
	return headers, body
}

func isIncompleteOgg(err error) bool {
	return errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF)
}

func skipContinuedOggPages(buf []byte) []byte {
	out, ok := alignOpusJoin(buf)
	if !ok {
		return nil
	}
	return out
}

// alignOpusJoin returns audio that starts on a fresh Ogg page. Leading
// continued pages are dropped. A leading partial page is not emitted:
// ok is false and the caller must append more bytes and try again.
// Bytes that are not an Ogg stream are returned as-is.
func alignOpusJoin(buf []byte) (out []byte, ok bool) {
	if len(buf) == 0 {
		return nil, false
	}
	if !bytes.Contains(buf, []byte("OggS")) {
		return buf, true
	}

	for len(buf) > 0 {
		in := &sliceReader{b: buf}
		page, err := ogg.NewDecoder(in).Decode()
		if isIncompleteOgg(err) {
			return nil, false
		}
		if err != nil {
			buf = buf[1:]
			continue
		}
		if page.Type&ogg.COP != 0 {
			buf = buf[in.n:]
			continue
		}
		return buf, true
	}
	return nil, false
}

type sliceReader struct {
	b []byte
	n int
}

func (s *sliceReader) Read(p []byte) (int, error) {
	if s.n >= len(s.b) {
		return 0, io.EOF
	}
	n := copy(p, s.b[s.n:])
	s.n += n
	return n, nil
}
