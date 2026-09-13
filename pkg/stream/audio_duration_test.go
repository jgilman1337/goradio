package stream

import (
	"testing"
	"time"

	"github.com/jgilman1337/goradio/pkg/atypes"
)

// TestOpusEncodedAudioDurationUsesGranuleDeltas checks that two 20 ms pages
// at 48 kHz sum to 40 ms, and that lastGranule carries into the next chunk.
func TestOpusEncodedAudioDurationUsesGranuleDeltas(t *testing.T) {
	first := makeOggPage(0, 960, 1, 2, []byte("a"))
	second := makeOggPage(0, 1920, 1, 3, []byte("b"))
	var granule uint64
	got := EncodedAudioDuration(atypes.FormatOPUS, first, &granule)
	if got != 20*time.Millisecond {
		t.Fatalf("first page = %s, want 20ms", got)
	}
	if granule != 960 {
		t.Fatalf("granule = %d, want 960", granule)
	}
	got = EncodedAudioDuration(atypes.FormatOPUS, second, &granule)
	if got != 20*time.Millisecond {
		t.Fatalf("second page = %s, want 20ms (delta from 960)", got)
	}
	if granule != 1920 {
		t.Fatalf("granule = %d, want 1920", granule)
	}
}

// TestOpusEncodedAudioDurationOneSecondPage checks a 48 kHz granule of 48000.
func TestOpusEncodedAudioDurationOneSecondPage(t *testing.T) {
	page := makeOggPage(0, 48000, 1, 2, []byte("sec"))
	got := EncodedAudioDuration(atypes.FormatOPUS, page, nil)
	if got != time.Second {
		t.Fatalf("duration = %s, want 1s", got)
	}
}

// TestOpusEncodedAudioDurationSkipsZeroGranule ignores comment-style pages.
func TestOpusEncodedAudioDurationSkipsZeroGranule(t *testing.T) {
	tags := makeOggPage(0, 0, 1, 1, []byte("OpusTags"))
	got := EncodedAudioDuration(atypes.FormatOPUS, tags, nil)
	if got != 0 {
		t.Fatalf("comment page duration = %s, want 0", got)
	}
}

// TestMP3EncodedAudioDurationReadsOneLayer3Frame builds a single MPEG1 L3
// frame at 128 kbps / 44.1 kHz and expects 1152 samples.
func TestMP3EncodedAudioDurationReadsOneLayer3Frame(t *testing.T) {
	const sr = 44100
	const br = 128
	frameLen := 144 * br * 1000 / sr
	frame := make([]byte, frameLen)
	frame[0] = 0xff
	frame[1] = 0xfb
	frame[2] = 0x90
	frame[3] = 0x00
	got := EncodedAudioDuration(atypes.FormatMP3, frame, nil)
	want := time.Duration(1152) * time.Second / sr
	if got != want {
		t.Fatalf("mp3 frame = %s, want %s", got, want)
	}
}

// TestMP3CarrySpansChunkBoundary checks a frame split across two chunks is
// counted once when carry-over is used.
func TestMP3CarrySpansChunkBoundary(t *testing.T) {
	const sr = 44100
	const br = 128
	frameLen := 144 * br * 1000 / sr
	frame := make([]byte, frameLen)
	frame[0] = 0xff
	frame[1] = 0xfb
	frame[2] = 0x90
	frame[3] = 0x00
	want := time.Duration(1152) * time.Second / sr

	split := frameLen / 2
	var carry MP3Carry
	first := carry.Duration(frame[:split])
	second := carry.Duration(frame[split:])
	got := first + second
	if got != want {
		t.Fatalf("split frame = %s, want %s (first=%s second=%s)", got, want, first, second)
	}
}

// TestADTSCarrySpansChunkBoundary checks a frame split across two chunks is
// counted once when carry-over is used.
func TestADTSCarrySpansChunkBoundary(t *testing.T) {
	const sr = 44100
	frameLen := 32
	frame := make([]byte, frameLen)
	frame[0] = 0xff
	frame[1] = 0xf1
	frame[2] = 0x50
	frame[3] = byte((frameLen >> 11) & 0x03)
	frame[4] = byte((frameLen >> 3) & 0xff)
	frame[5] = byte((frameLen & 0x07) << 5)
	want := 1024 * time.Second / sr

	split := frameLen / 2
	var carry ADTSCarry
	first := carry.Duration(frame[:split])
	second := carry.Duration(frame[split:])
	got := first + second
	if got != want {
		t.Fatalf("split frame = %s, want %s (first=%s second=%s)", got, want, first, second)
	}
	if len(carry.tail) != 0 {
		t.Fatalf("carry tail = %d bytes, want 0", len(carry.tail))
	}
}

// TestADTSEncodedAudioDurationReadsOneFrame builds a 1024-sample AAC-LC
// ADTS frame at 44.1 kHz.
func TestADTSEncodedAudioDurationReadsOneFrame(t *testing.T) {
	const sr = 44100
	frameLen := 32
	frame := make([]byte, frameLen)
	frame[0] = 0xff
	frame[1] = 0xf1
	frame[2] = 0x50
	frame[3] = byte((frameLen >> 11) & 0x03)
	frame[4] = byte((frameLen >> 3) & 0xff)
	frame[5] = byte((frameLen & 0x07) << 5)
	got := EncodedAudioDuration(atypes.FormatAAC, frame, nil)
	want := 1024 * time.Second / sr
	if got != want {
		t.Fatalf("adts frame = %s, want %s", got, want)
	}
}
