package stream

import (
	"bytes"
	"encoding/binary"
	"os/exec"
	"testing"

	"github.com/mccoyst/ogg"
)

func TestOpusPreambleSplitsHeadersAndAudio(t *testing.T) {
	id := makeOggPage(ogg.BOS, 0, 1, 0, []byte("OpusHead............"))
	tags := makeOggPage(0, 0, 1, 1, []byte("OpusTags"))
	audio := makeOggPage(0, 960, 1, 2, []byte("audio-packet"))

	p := NewOpusPreamble()
	headers, body := p.Feed(concat(id, tags[:len(tags)/2]))
	if headers != nil || body != nil {
		t.Fatalf("partial comment page should wait, headers=%d body=%d", len(headers), len(body))
	}

	headers, body = p.Feed(concat(tags[len(tags)/2:], audio))
	if !bytes.Equal(headers, concat(id, tags)) {
		t.Fatalf("headers mismatch: got %d bytes, want %d", len(headers), len(id)+len(tags))
	}
	if !bytes.Equal(body, audio) {
		t.Fatalf("body mismatch: got %d bytes", len(body))
	}
}

func TestOpusPreambleResetCollectsNewHeaders(t *testing.T) {
	first := concat(
		makeOggPage(ogg.BOS, 0, 1, 0, []byte("OpusHead............")),
		makeOggPage(0, 0, 1, 1, []byte("OpusTags")),
	)
	second := concat(
		makeOggPage(ogg.BOS, 0, 2, 0, []byte("OpusHead............")),
		makeOggPage(0, 0, 2, 1, []byte("OpusTags")),
		makeOggPage(0, 480, 2, 2, []byte("a")),
	)

	p := NewOpusPreamble()
	headers, body := p.Feed(first)
	if headers != nil || body != nil {
		t.Fatal("header pages alone should wait for the first audio page")
	}
	p.Reset()
	headers, body = p.Feed(second)
	if !bytes.HasPrefix(headers, []byte("OggS")) {
		t.Fatal("expected second-stream headers")
	}
	if len(body) == 0 {
		t.Fatal("expected audio after second headers")
	}
}

func TestSkipContinuedOggPages(t *testing.T) {
	cont := makeOggPage(ogg.COP, 1920, 1, 3, []byte("tail"))
	fresh := makeOggPage(0, 2880, 1, 4, []byte("fresh"))
	got := skipContinuedOggPages(concat(cont, fresh))
	if !bytes.Equal(got, fresh) {
		t.Fatalf("got %d bytes, want fresh page (%d)", len(got), len(fresh))
	}
}

func TestAlignOpusJoinHoldsPartialPage(t *testing.T) {
	fresh := makeOggPage(0, 2880, 1, 4, []byte("fresh"))
	out, ok := alignOpusJoin(fresh[:len(fresh)/2])
	if ok || out != nil {
		t.Fatal("partial page must wait for the rest of the page")
	}
	out, ok = alignOpusJoin(fresh)
	if !ok || !bytes.Equal(out, fresh) {
		t.Fatalf("complete page should be ready, ok=%v n=%d", ok, len(out))
	}
}

func TestOpusPreambleFromFFmpeg(t *testing.T) {
	data := ffmpegOpus(t)
	p := NewOpusPreamble()
	headers, body := p.Feed(data)
	if len(headers) == 0 {
		t.Fatal("expected Ogg Opus headers from ffmpeg")
	}
	if !bytes.Contains(headers, []byte("OpusHead")) || !bytes.Contains(headers, []byte("OpusTags")) {
		t.Fatal("headers missing OpusHead or OpusTags")
	}
	if len(body) == 0 {
		t.Fatal("expected Opus audio pages")
	}
	if bytes.Contains(body, []byte("OpusHead")) {
		t.Fatal("audio body should not include identification header")
	}
}

func ffmpegOpus(t *testing.T) []byte {
	t.Helper()
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	cmd := exec.Command("ffmpeg", "-hide_banner", "-nostdin", "-f", "lavfi",
		"-i", "sine=frequency=440:duration=0.5",
		"-c:a", "libopus", "-b:a", "64k", "-ar", "48000", "-f", "opus", "-")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("ffmpeg opus: %v", err)
	}
	if len(out) == 0 {
		t.Fatal("ffmpeg opus wrote nothing")
	}
	return out
}

func makeOggPage(headerType byte, granule uint64, serial, seq uint32, packet []byte) []byte {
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

func concat(parts ...[]byte) []byte {
	return bytes.Join(parts, nil)
}
