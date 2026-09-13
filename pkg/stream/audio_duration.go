package stream

import (
	"time"

	"github.com/mccoyst/ogg"

	"github.com/jgilman1337/goradio/pkg/atypes"
)

// opusGranuleRate is the RFC 7845 granule clock. Opus pages always count
// samples at 48 kHz, even when the encoder PCM rate is 44.1 kHz.
const opusGranuleRate = 48000

// mp3BitrateKbps is bitrate_index by MPEG version (1 vs 2/2.5) and layer
// (1, 2, 3). Index 0 is reserved; index 15 is invalid.
var mp3BitrateKbps = [2][3][16]int{
	{
		{0, 32, 64, 96, 128, 160, 192, 224, 256, 288, 320, 352, 384, 416, 448, 0},
		{0, 32, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320, 384, 0},
		{0, 32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320, 0},
	},
	{
		{0, 32, 48, 56, 64, 80, 96, 112, 128, 144, 160, 176, 192, 224, 256, 0},
		{0, 8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160, 0},
		{0, 8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160, 0},
	},
}

// mp3SampleRateHz is sampling_frequency by MPEG version: 1, 2, 2.5.
var mp3SampleRateHz = [3][4]int{
	{44100, 48000, 32000, 0},
	{22050, 24000, 16000, 0},
	{11025, 12000, 8000, 0},
}

// adtsSampleRateHz is the AAC sampling_frequency_index table.
var adtsSampleRateHz = [16]int{
	96000, 88200, 64000, 48000, 44100, 32000, 24000, 22050,
	16000, 12000, 11025, 8000, 7350, 0, 0, 0,
}

// MP3Carry retains trailing bytes after the last complete MPEG frame so
// ReadFull chunk boundaries do not under-count audible duration.
type MP3Carry struct {
	// tail is encoded bytes after the last complete frame in the prior chunk.
	tail []byte
}

// Reset clears carry-over state at song boundaries.
func (c *MP3Carry) Reset() {
	if c == nil {
		return
	}
	c.tail = c.tail[:0]
}

// Duration returns the audible length in encoded plus any carried tail from
// the previous chunk, then stores a new tail after the last complete frame.
func (c *MP3Carry) Duration(encoded []byte) time.Duration {
	if c == nil {
		return mp3Duration(encoded)
	}
	if len(encoded) == 0 && len(c.tail) == 0 {
		return 0
	}
	buf := append(append([]byte(nil), c.tail...), encoded...)
	i := 0
	if len(c.tail) == 0 {
		// ID3 applies only at the start of the encoded stream.
		i = skipID3v2(buf)
	}
	var total time.Duration
	lastComplete := i
	for i < len(buf)-4 {
		hdr := buf[i:]
		frameLen, dur, ok := mp3Frame(hdr)
		if !ok {
			i++
			continue
		}
		total += dur
		lastComplete = i + frameLen
		i += frameLen
	}
	c.tail = append(c.tail[:0], buf[lastComplete:]...)
	return total
}

// ADTSCarry retains trailing bytes after the last complete ADTS frame so
// ReadFull chunk boundaries do not under-count audible duration.
type ADTSCarry struct {
	// tail is encoded bytes after the last complete frame in the prior chunk.
	tail []byte
}

// Reset clears carry-over state at song boundaries.
func (c *ADTSCarry) Reset() {
	if c == nil {
		return
	}
	c.tail = c.tail[:0]
}

// Duration returns the audible length in encoded plus any carried tail from
// the previous chunk, then stores a new tail after the last complete frame.
func (c *ADTSCarry) Duration(encoded []byte) time.Duration {
	if c == nil {
		return adtsDuration(encoded)
	}
	if len(encoded) == 0 && len(c.tail) == 0 {
		return 0
	}
	buf := append(append([]byte(nil), c.tail...), encoded...)
	var total time.Duration
	lastComplete := 0
	i := 0
	for i < len(buf)-7 {
		frameLen, dur, ok := adtsFrame(buf[i:])
		if !ok {
			i++
			continue
		}
		total += dur
		lastComplete = i + frameLen
		i += frameLen
	}
	c.tail = append(c.tail[:0], buf[lastComplete:]...)
	return total
}

// EncodedAudioDuration is the audible length represented by one published
// encoded chunk. Opus uses Ogg granule deltas at 48 kHz. MP3 and AAC walk
// MPEG frames. lastGranule is the previous Opus page granule so the next
// chunk’s delta is exact; it is ignored for MP3 and AAC. A nil lastGranule
// treats the first granule in encoded as the duration of this chunk alone.
func EncodedAudioDuration(format atypes.Format, encoded []byte, lastGranule *uint64) time.Duration {
	// Empty publishes have no playable time.
	if len(encoded) == 0 {
		return 0
	}
	switch format {
	case atypes.FormatOPUS:
		return opusPageDuration(encoded, lastGranule)
	case atypes.FormatMP3:
		return mp3Duration(encoded)
	case atypes.FormatAAC:
		return adtsDuration(encoded)
	default:
		return 0
	}
}

// opusPageDuration sums granule deltas across complete Ogg pages. Incomplete
// trailing bytes are ignored; the next chunk will include them.
func opusPageDuration(encoded []byte, lastGranule *uint64) time.Duration {
	var samples uint64
	granule := uint64(0)
	// Carry the previous page so this chunk is a delta, not a restart.
	if lastGranule != nil {
		granule = *lastGranule
	}
	buf := encoded
	for len(buf) > 0 {
		in := &sliceReader{b: buf}
		page, err := ogg.NewDecoder(in).Decode()
		// A truncated page belongs to the next Read, not this duration.
		if isIncompleteOgg(err) {
			break
		}
		// Skip junk until the next OggS capture pattern.
		if err != nil {
			buf = buf[1:]
			continue
		}
		buf = buf[in.n:]
		// Header, continued, and “no granule” pages are not audible time.
		if page.Granule <= 0 {
			continue
		}
		pageGranule := uint64(page.Granule)
		// Later pages in the same bitstream contribute only the delta.
		if granule > 0 && pageGranule > granule {
			samples += pageGranule - granule
		} else if granule == 0 {
			// First audio page: granule is samples from the start of the stream.
			samples += pageGranule
		}
		granule = pageGranule
	}
	// Persist the last granule even when this chunk added no samples.
	if lastGranule != nil {
		*lastGranule = granule
	}
	if samples == 0 {
		return 0
	}
	return time.Duration(samples) * time.Second / opusGranuleRate
}

// mp3Duration walks MPEG audio frames, skipping an optional ID3v2 header.
func mp3Duration(encoded []byte) time.Duration {
	i := skipID3v2(encoded)
	var total time.Duration
	for i < len(encoded)-4 {
		hdr := encoded[i:]
		frameLen, dur, ok := mp3Frame(hdr)
		// Hunt byte-by-byte until a valid MPEG header and complete frame.
		if !ok {
			i++
			continue
		}
		total += dur
		i += frameLen
	}
	return total
}

// adtsDuration walks AAC ADTS frames.
func adtsDuration(encoded []byte) time.Duration {
	i := 0
	var total time.Duration
	for i < len(encoded)-7 {
		frameLen, dur, ok := adtsFrame(encoded[i:])
		// Hunt byte-by-byte until a complete ADTS frame is present.
		if !ok {
			i++
			continue
		}
		total += dur
		i += frameLen
	}
	return total
}

// skipID3v2 returns the offset after an ID3v2 tag, or 0 when none is present.
func skipID3v2(b []byte) int {
	// ID3v2 is a 10-byte header plus a synchsafe size; anything else is audio.
	if len(b) < 10 || string(b[0:3]) != "ID3" {
		return 0
	}
	size := int(b[6])&0x7f<<21 | int(b[7])&0x7f<<14 | int(b[8])&0x7f<<7 | int(b[9])&0x7f
	end := 10 + size
	if end > len(b) {
		return len(b)
	}
	return end
}

// mp3Frame parses one MPEG frame header at the start of b.
func mp3Frame(b []byte) (frameLen int, dur time.Duration, ok bool) {
	if len(b) < 4 {
		return 0, 0, false
	}
	if b[0] != 0xff || b[1]&0xe0 != 0xe0 {
		return 0, 0, false
	}
	verID := b[1] >> 3 & 0x03
	layerID := b[1] >> 1 & 0x03
	// MPEG version 01 and layer 00 are reserved.
	if verID == 1 || layerID == 0 {
		return 0, 0, false
	}
	bitrateIdx := int(b[2] >> 4)
	srIdx := int(b[2] >> 2 & 0x03)
	padding := int(b[2] >> 1 & 0x01)
	ver := 0
	srVer := 0
	switch verID {
	case 3:
		ver = 0
		srVer = 0
	case 2:
		ver = 1
		srVer = 1
	case 0:
		ver = 1
		srVer = 2
	}
	layer := 3 - int(layerID)
	if layer < 0 || layer > 2 {
		return 0, 0, false
	}
	br := mp3BitrateKbps[ver][layer][bitrateIdx]
	sr := mp3SampleRateHz[srVer][srIdx]
	if br == 0 || sr == 0 {
		return 0, 0, false
	}
	samples := 1152
	if layer == 0 {
		samples = 384
	} else if layer == 2 && ver == 1 {
		samples = 576
	}
	if layer == 0 {
		frameLen = (12*br*1000/sr + padding) * 4
	} else {
		frameLen = 144*br*1000/sr + padding
		if ver == 1 && layer == 2 {
			frameLen = 72*br*1000/sr + padding
		}
	}
	if frameLen < 4 || frameLen > len(b) {
		return 0, 0, false
	}
	dur = time.Duration(samples) * time.Second / time.Duration(sr)
	return frameLen, dur, true
}

// adtsFrame parses one ADTS frame header at the start of b.
func adtsFrame(b []byte) (frameLen int, dur time.Duration, ok bool) {
	if len(b) < 7 {
		return 0, 0, false
	}
	if b[0] != 0xff || b[1]&0xf0 != 0xf0 {
		return 0, 0, false
	}
	srIdx := int(b[2] >> 2 & 0x0f)
	sr := adtsSampleRateHz[srIdx]
	frameLen = int(b[3]&0x03)<<11 | int(b[4])<<3 | int(b[5]>>5)
	if sr == 0 || frameLen < 7 || frameLen > len(b) {
		return 0, 0, false
	}
	dur = 1024 * time.Second / time.Duration(sr)
	return frameLen, dur, true
}
