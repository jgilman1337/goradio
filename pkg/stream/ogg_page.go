package stream

import (
	"encoding/binary"

	"github.com/mccoyst/ogg"
)

const oggMaxPagePayload = 255 * 255

// encodeOggPacket writes one codec packet as Ogg pages. CRC uses the same
// polynomial as github.com/mccoyst/ogg (that package's crc32 is unexported).
func encodeOggPacket(headerType byte, granule uint64, serial, seq uint32, packet []byte) []byte {
	if packet == nil {
		packet = []byte{}
	}
	var out []byte
	remaining := packet
	first := true
	for {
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

func encodeOggPage(headerType byte, granule uint64, serial, seq uint32, packet []byte) []byte {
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

func oggCRC(page []byte) uint32 {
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

	zeroed := append([]byte(nil), page...)
	zeroed[22], zeroed[23], zeroed[24], zeroed[25] = 0, 0, 0, 0
	var crc uint32
	for _, v := range zeroed {
		crc = (crc << 8) ^ table[byte(crc>>24)^v]
	}
	return crc
}
