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
	// buf holds bytes that are not yet a complete Ogg page, plus any
	// remainder after a successful decode.
	buf []byte
	// headers is the concatenated identification and comment pages for
	// the current logical bitstream.
	headers []byte
	// headerDone is true after the first audio (non-header) page, so
	// later pages are treated as body rather than comments.
	headerDone bool
	// sawBOS is true after the identification page of this bitstream.
	sawBOS bool
	// serial is the Ogg serial from the last fully decoded page.
	serial uint32
	// hasSerial is true once serial is known, so EndOfStream can emit EOS.
	hasSerial bool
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
	// Accumulate the next FFmpeg write; a page often straddles two reads.
	if len(b) > 0 {
		p.buf = append(p.buf, b...)
	}

	for len(p.buf) > 0 {
		in := &sliceReader{b: p.buf}
		page, err := ogg.NewDecoder(in).Decode()
		// An incomplete page is not an error: wait for more bytes rather
		// than treating a truncated capture pattern as garbage.
		if isIncompleteOgg(err) {
			return headers, body
		}
		if err != nil {
			// Skip one byte and resync; live pipes can contain junk
			// before the next OggS capture pattern.
			p.buf = p.buf[1:]
			continue
		}

		raw := append([]byte(nil), p.buf[:in.n]...)
		p.buf = p.buf[in.n:]
		p.serial = page.Serial
		p.hasSerial = true

		// A new BOS after headers means FFmpeg started another logical
		// stream (song boundary). Return the previous body first so the
		// caller can flush it, then collect the new identification page.
		if page.Type&ogg.BOS != 0 && p.headerDone {
			if len(body) > 0 {
				// Flush audio from the previous bitstream before collecting
				// the new identification page on the next Feed.
				p.buf = append(raw, p.buf...)
				return headers, body
			}
			p.headers = nil
			p.headerDone = false
			p.sawBOS = false
		}

		if !p.headerDone {
			if !p.sawBOS {
				// Drop pages until identification so a mid-stream
				// join does not treat audio as OpusHead.
				if page.Type&ogg.BOS == 0 {
					continue
				}
				p.sawBOS = true
				p.headers = append(p.headers, raw...)
				continue
			}
			// Comment pages have granule 0 and are not EOS; the first
			// audio page ends the preamble and is also copied to body.
			if page.Granule == 0 && page.Type&ogg.EOS == 0 {
				p.headers = append(p.headers, raw...)
				continue
			}
			p.headerDone = true
			headers = append([]byte(nil), p.headers...)
		}

		// FFmpeg closes each per-file encode with EOS. Drop empty EOS pages and
		// clear EOS on the final audio page so continuous listeners keep going.
		if page.Type&ogg.EOS != 0 && page.Type&ogg.BOS == 0 {
			if !oggPageHasPayload(page) {
				continue
			}
			raw = clearOggEOS(raw)
		}

		body = append(body, raw...)
	}
	return headers, body
}

// sliceReader is an io.Reader over a byte slice that records how many bytes
// the Ogg decoder consumed, so the caller can drop a finished page from buf.
type sliceReader struct {
	// b is the unread page stream.
	b []byte
	// n is the number of bytes already delivered to Read.
	n int
}

// Read copies unread bytes into p and advances n so Decode's consumption
// can be sliced off the original buffer.
func (s *sliceReader) Read(p []byte) (int, error) {
	if s.n >= len(s.b) {
		// The Ogg decoder has consumed this page; Feed slices buf by n.
		return 0, io.EOF
	}
	n := copy(p, s.b[s.n:])
	s.n += n
	return n, nil
}

// oggPageHasPayload reports whether an Ogg page carries non-empty packets.
func oggPageHasPayload(page ogg.Page) bool {
	return len(page.Packet) > 0
}

// isIncompleteOgg reports whether Decode stopped because the page was
// truncated, not because the bytes were invalid.
func isIncompleteOgg(err error) bool {
	return errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF)
}

// skipContinuedOggPages drops leading continued Ogg pages so a late joiner
// starts on a fresh packet. Incomplete input yields nil.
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
	// Non-Ogg payloads (tests, or a misconfigured format) should not wait
	// for a capture pattern that will never arrive.
	if !bytes.Contains(buf, []byte("OggS")) {
		return buf, true
	}

	for len(buf) > 0 {
		in := &sliceReader{b: buf}
		page, err := ogg.NewDecoder(in).Decode()
		if isIncompleteOgg(err) {
			// Need more bytes before this page can be decoded.
			return nil, false
		}
		if err != nil {
			// Skip a junk byte and hunt for the next OggS capture.
			buf = buf[1:]
			continue
		}
		// COP pages continue a packet that started before this joiner;
		// emitting them would make libogg reject the stream.
		if page.Type&ogg.COP != 0 {
			buf = buf[in.n:]
			continue
		}
		return buf, true
	}
	return nil, false
}
