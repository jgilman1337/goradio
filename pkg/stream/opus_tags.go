package stream

import (
	"bytes"
	"encoding/binary"
	"strconv"
	"strings"
	"unicode"

	"github.com/mccoyst/ogg"
)

// opusTagsMagic is the RFC 7845 comment-header identifier at the start of
// the second Opus codec packet.
var opusTagsMagic = []byte("OpusTags")

// capturedPage is one decoded Ogg page plus a copy of its packet bytes so
// comment packets can be rewritten without aliasing the decoder buffer.
type capturedPage struct {
	// page is the decoded Ogg page header (type, serial, granule).
	page ogg.Page
	// packet is a copy of the codec payload for this page.
	packet []byte
}

// StampOpusTags copies identification/comment headers and writes
// POSITION_MS and DURATION_MS. DURATION_MS is the audible length after
// leading and trailing silence. Negative positionMS leaves POSITION_MS
// unchanged. Non-positive durationMS leaves DURATION_MS unchanged.
// The live audio pages are not rewritten.
func StampOpusTags(headers []byte, positionMS, durationMS int64) []byte {
	if positionMS < 0 && durationMS <= 0 {
		return headers
	}
	pages, ok := decodeOggPages(headers)
	if !ok || len(pages) < 2 {
		return headers
	}
	if !bytes.HasPrefix(pages[0].packet, []byte("OpusHead")) {
		return headers
	}

	// Comment packets can span continued pages; gather them before rewrite.
	tags := append([]byte(nil), pages[1].packet...)
	for i := 2; i < len(pages); i++ {
		if pages[i].page.Type&ogg.COP == 0 {
			break
		}
		tags = append(tags, pages[i].packet...)
	}

	// Stamp audible length first so a later POSITION_MS rewrite cannot
	// drop DURATION_MS.
	if durationMS > 0 {
		stamped, ok := setOpusComment(tags, "DURATION_MS", strconv.FormatInt(durationMS, 10))
		if !ok {
			return headers
		}
		tags = stamped
	}
	if positionMS >= 0 {
		stamped, ok := setOpusComment(tags, "POSITION_MS", strconv.FormatInt(positionMS, 10))
		if !ok {
			return headers
		}
		tags = stamped
	}

	serial := pages[0].page.Serial
	out := encodeOggPacket(ogg.BOS, 0, serial, 0, pages[0].packet)
	out = append(out, encodeOggPacket(0, 0, serial, 1, tags)...)
	return out
}

// StampOpusMetadata rewrites OpusTags from canonical listener metadata while
// preserving the supplied OpusHead and Ogg framing.
func StampOpusMetadata(headers []byte, metadata ListenerMetadata, firstFrame bool) []byte {
	pages, ok := decodeOggPages(headers)
	if !ok || len(pages) < 2 || !bytes.HasPrefix(pages[0].packet, []byte("OpusHead")) {
		return headers
	}

	tags := append([]byte(nil), pages[1].packet...)
	for i := 2; i < len(pages); i++ {
		if pages[i].page.Type&ogg.COP == 0 {
			break
		}
		tags = append(tags, pages[i].packet...)
	}
	if !bytes.HasPrefix(tags, opusTagsMagic) {
		return headers
	}
	for _, comment := range metadata.MarshalOpus(firstFrame) {
		parts := strings.SplitN(comment, "=", 2)
		if len(parts) != 2 {
			continue
		}
		var replaced bool
		tags, replaced = setOpusComment(tags, parts[0], parts[1])
		if !replaced {
			return headers
		}
	}

	serial := pages[0].page.Serial
	out := encodeOggPacket(ogg.BOS, 0, serial, 0, pages[0].packet)
	return append(out, encodeOggPacket(0, 0, serial, 1, tags)...)
}

// stampOpusPosition copies identification/comment headers and sets
// POSITION_MS so a late /listen joiner can sync a now-playing clock.
func stampOpusPosition(headers []byte, positionMS int64) []byte {
	return StampOpusTags(headers, positionMS, -1)
}

// stripOpusEncoderTags rebuilds identification + comment pages with an empty
// vendor string and without encoder-written comments. Listener tags stay.
func stripOpusEncoderTags(headers []byte) []byte {
	pages, ok := decodeOggPages(headers)
	if !ok || len(pages) < 2 {
		return headers
	}
	if !bytes.HasPrefix(pages[0].packet, []byte("OpusHead")) {
		return headers
	}

	// Comment packets can span continued pages; gather them before filtering.
	tags := append([]byte(nil), pages[1].packet...)
	for i := 2; i < len(pages); i++ {
		if pages[i].page.Type&ogg.COP == 0 {
			break
		}
		tags = append(tags, pages[i].packet...)
	}
	cleaned, ok := filterOpusComments(tags)
	if !ok {
		return headers
	}

	serial := pages[0].page.Serial
	out := encodeOggPacket(ogg.BOS, 0, serial, 0, pages[0].packet)
	out = append(out, encodeOggPacket(0, 0, serial, 1, cleaned)...)
	return out
}

// setOpusComment replaces or appends a KEY=value comment while keeping the
// vendor string and every other comment. ok is false if the packet is not
// a well-formed OpusTags blob.
func setOpusComment(packet []byte, key, value string) ([]byte, bool) {
	if !bytes.HasPrefix(packet, opusTagsMagic) {
		return nil, false
	}
	rest := packet[len(opusTagsMagic):]
	if len(rest) < 4 {
		return nil, false
	}
	vendorLen := binary.LittleEndian.Uint32(rest)
	rest = rest[4:]
	if uint32(len(rest)) < vendorLen {
		return nil, false
	}
	vendor := append([]byte(nil), rest[:vendorLen]...)
	rest = rest[vendorLen:]
	if len(rest) < 4 {
		return nil, false
	}
	n := binary.LittleEndian.Uint32(rest)
	rest = rest[4:]
	prefix := []byte(key + "=")
	var kept [][]byte
	for i := uint32(0); i < n; i++ {
		if len(rest) < 4 {
			return nil, false
		}
		clen := binary.LittleEndian.Uint32(rest)
		rest = rest[4:]
		if uint32(len(rest)) < clen {
			return nil, false
		}
		comment := rest[:clen]
		rest = rest[clen:]
		// Drop an existing key so POSITION_MS is not duplicated when a
		// late joiner is stamped more than once from the same headers.
		if len(comment) >= len(prefix) && bytes.EqualFold(comment[:len(prefix)], prefix) {
			continue
		}
		kept = append(kept, append([]byte(nil), comment...))
	}
	kept = append(kept, []byte(key+"="+value))

	out := append([]byte(nil), opusTagsMagic...)
	out = binary.LittleEndian.AppendUint32(out, uint32(len(vendor)))
	out = append(out, vendor...)
	out = binary.LittleEndian.AppendUint32(out, uint32(len(kept)))
	for _, comment := range kept {
		out = binary.LittleEndian.AppendUint32(out, uint32(len(comment)))
		out = append(out, comment...)
	}
	return out, true
}

// decodeOggPages splits a header blob into pages. ok is false if any page
// is truncated or not Ogg, so callers leave the original bytes unchanged.
func decodeOggPages(buf []byte) ([]capturedPage, bool) {
	var pages []capturedPage
	rest := buf
	for len(rest) > 0 {
		in := &sliceReader{b: rest}
		page, err := ogg.NewDecoder(in).Decode()
		if err != nil {
			return nil, false
		}
		pages = append(pages, capturedPage{
			page:   page,
			packet: append([]byte(nil), page.Packet...),
		})
		rest = rest[in.n:]
	}
	return pages, true
}

// filterOpusComments keeps listener-facing comments, clears the vendor
// string, and drops encoder/container junk. ok is false if the packet is
// not a well-formed OpusTags blob.
func filterOpusComments(packet []byte) ([]byte, bool) {
	if !bytes.HasPrefix(packet, opusTagsMagic) {
		return nil, false
	}
	rest := packet[len(opusTagsMagic):]
	if len(rest) < 4 {
		return nil, false
	}
	vendorLen := binary.LittleEndian.Uint32(rest)
	rest = rest[4:]
	if uint32(len(rest)) < vendorLen {
		return nil, false
	}
	// Vendor is discarded; IcecastMetadataPlayer should not see Lavf/Lavc.
	rest = rest[vendorLen:]
	if len(rest) < 4 {
		return nil, false
	}
	n := binary.LittleEndian.Uint32(rest)
	rest = rest[4:]

	var kept [][]byte
	for i := uint32(0); i < n; i++ {
		if len(rest) < 4 {
			return nil, false
		}
		clen := binary.LittleEndian.Uint32(rest)
		rest = rest[4:]
		if uint32(len(rest)) < clen {
			return nil, false
		}
		comment := rest[:clen]
		rest = rest[clen:]
		if dropOpusComment(comment) {
			continue
		}
		kept = append(kept, append([]byte(nil), comment...))
	}

	out := make([]byte, 0, 8+4+4)
	out = append(out, opusTagsMagic...)
	out = binary.LittleEndian.AppendUint32(out, 0)
	out = binary.LittleEndian.AppendUint32(out, uint32(len(kept)))
	for _, comment := range kept {
		out = binary.LittleEndian.AppendUint32(out, uint32(len(comment)))
		out = append(out, comment...)
	}
	return out, true
}

// dropOpusComment reports whether a Vorbis-style comment is encoder or
// container metadata that should not reach listeners.
func dropOpusComment(comment []byte) bool {
	key := comment
	if i := bytes.IndexByte(comment, '='); i >= 0 {
		key = comment[:i]
	}
	name := strings.ToUpper(string(key))
	switch name {
	case "ENCODER", "ENCODER_OPTIONS", "ENCODED_BY", "ENCODING", "VENDOR",
		"VENDOR_STRING", "VENDOR_ID", "LANGUAGE", "HANDLER_NAME",
		"MAJOR_BRAND", "MINOR_VERSION", "COMPATIBLE_BRANDS", "CREATION_TIME",
		"COMPILATION", "GAPLESS_PLAYBACK", "RATING", "MEDIA_TYPE", "TOOL":
		return true
	}
	return strings.HasPrefix(name, "SORT_") || isLavfComment(name, comment)
}

// isLavfComment reports COMMENT/DESCRIPTION values that are FFmpeg
// encoder banners rather than listener-facing liner notes.
func isLavfComment(name string, comment []byte) bool {
	if name != "COMMENT" && name != "DESCRIPTION" {
		return false
	}
	value := comment
	if i := bytes.IndexByte(comment, '='); i >= 0 {
		value = comment[i+1:]
	}
	s := strings.ToLower(string(bytes.TrimFunc(value, unicode.IsSpace)))
	return strings.Contains(s, "lavf") || strings.Contains(s, "ffmpeg") || strings.Contains(s, "lavc")
}
