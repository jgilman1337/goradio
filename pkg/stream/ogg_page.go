package stream

import (
	"encoding/binary"

	"github.com/mccoyst/ogg"
)

// oggMaxPagePayload is the largest body an Ogg page can carry: 255
// segments of 255 bytes each (RFC 3533). Packets larger than this are split
// across continued pages.
const oggMaxPagePayload = 255 * 255

// encodeOggPacket writes one codec packet as one or more Ogg pages. CRC uses
// the same polynomial as github.com/mccoyst/ogg (that package's crc32 is
// unexported). A nil packet becomes an empty page body so BOS/EOS can still
// be emitted.
func encodeOggPacket(headerType byte, granule uint64, serial, seq uint32, packet []byte) []byte {
	// The encoder always writes a page, even when the caller has no payload.
	if packet == nil {
		packet = []byte{}
	}
	var out []byte
	remaining := packet
	first := true
	for {
		// RFC 3533 caps a page at 255*255 bytes; leftover bytes become
		// continued pages with the COP flag and the next sequence number.
		chunk := remaining
		if len(chunk) > oggMaxPagePayload {
			chunk = remaining[:oggMaxPagePayload]
		}
		ht := headerType
		if !first {
			ht |= ogg.COP
		}
		out = append(out, encodeOggPage(ht, granule, serial, seq, chunk)...)
		seq++
		first = false
		remaining = remaining[len(chunk):]
		if len(remaining) == 0 {
			break
		}
	}
	return out
}

// encodeOggPage serializes a single Ogg page: capture pattern, type, granule,
// serial, sequence, CRC placeholder, segment table, then the packet bytes.
func encodeOggPage(headerType byte, granule uint64, serial, seq uint32, packet []byte) []byte {
	// Build the lacing table: 255 means “another 255-byte slice follows”.
	// A packet that ends exactly on a 255-byte boundary needs a trailing 0
	// so the decoder knows the packet is complete.
	var segs []byte
	remaining := packet
	for {
		if len(remaining) >= 255 {
			segs = append(segs, 255)
			remaining = remaining[255:]
			if len(remaining) == 0 {
				segs = append(segs, 0)
				break
			}
			continue
		}
		segs = append(segs, byte(len(remaining)))
		break
	}

	// 27-byte header + segment table + payload; CRC is filled after the
	// rest of the page is laid out so the checksum covers the real bytes.
	buf := make([]byte, 0, 27+len(segs)+len(packet))
	buf = append(buf, "OggS"...)
	buf = append(buf, 0, headerType)
	var tmp [8]byte
	binary.LittleEndian.PutUint64(tmp[:], granule)
	buf = append(buf, tmp[:]...)
	binary.LittleEndian.PutUint32(tmp[:4], serial)
	buf = append(buf, tmp[:4]...)
	binary.LittleEndian.PutUint32(tmp[:4], seq)
	buf = append(buf, tmp[:4]...)
	buf = append(buf, 0, 0, 0, 0)
	buf = append(buf, byte(len(segs)))
	buf = append(buf, segs...)
	buf = append(buf, packet...)

	crc := oggCRC(buf)
	binary.LittleEndian.PutUint32(buf[22:26], crc)
	return buf
}

// oggCRCTable is the RFC 3533 CRC-32 table, shared by header rewrites and
// per-listener granule rebasing on the live /listen path.
var oggCRCTable = func() [256]uint32 {
	var table [256]uint32
	const poly = 0x04c11db7
	for i := range table {
		r := uint32(i) << 24
		for range 8 {
			if r&0x80000000 != 0 {
				r = (r << 1) ^ poly
			} else {
				r <<= 1
			}
		}
		table[i] = r
	}
	return table
}()

// clearOggEOS removes the EOS flag from a framed page and refreshes its CRC.
// Continuous /listen bodies must not signal end-of-stream to browsers.
func clearOggEOS(page []byte) []byte {
	if len(page) < 27 {
		return page
	}
	out := append([]byte(nil), page...)
	out[5] &= ^byte(ogg.EOS)
	out[22], out[23], out[24], out[25] = 0, 0, 0, 0
	binary.LittleEndian.PutUint32(out[22:26], oggCRC(out))
	return out
}

// oggCRC computes the Ogg CRC-32 of a page, treating the checksum field itself
// as zeros so the value is independent of whatever placeholder is already there.
func oggCRC(page []byte) uint32 {
	// Zero the CRC bytes (offset 22–25) before folding so a second pass
	// over an already-checksummed page still yields the same result.
	zeroed := append([]byte(nil), page...)
	zeroed[22], zeroed[23], zeroed[24], zeroed[25] = 0, 0, 0, 0
	var crc uint32
	for _, v := range zeroed {
		crc = (crc << 8) ^ oggCRCTable[byte(crc>>24)^v]
	}
	return crc
}
