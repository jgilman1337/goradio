package stream

import (
	"bytes"
	"encoding/binary"
	"strconv"
	"strings"
	"unicode"

	"github.com/mccoyst/ogg"
)

var opusTagsMagic = []byte("OpusTags")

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

// stampOpusPosition copies identification/comment headers and sets
// POSITION_MS so a late /listen joiner can sync a now-playing clock.
// The live pipe is not rewritten.
func stampOpusPosition(headers []byte, positionMS int64) []byte {
	if positionMS < 0 {
		return headers
	}
	pages, ok := decodeOggPages(headers)
	if !ok || len(pages) < 2 {
		return headers
	}
	if !bytes.HasPrefix(pages[0].packet, []byte("OpusHead")) {
		return headers
	}
	tags := append([]byte(nil), pages[1].packet...)
	for i := 2; i < len(pages); i++ {
		if pages[i].page.Type&ogg.COP == 0 {
			break
		}
		tags = append(tags, pages[i].packet...)
	}
	stamped, ok := setOpusComment(tags, "POSITION_MS", strconv.FormatInt(positionMS, 10))
	if !ok {
		return headers
	}
	serial := pages[0].page.Serial
	out := encodeOggPacket(ogg.BOS, 0, serial, 0, pages[0].packet)
	out = append(out, encodeOggPacket(0, 0, serial, 1, stamped)...)
	return out
}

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

type capturedPage struct {
	page   ogg.Page
	packet []byte
}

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
