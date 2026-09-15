package stream

import (
	"bytes"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jgilman1337/goradio/pkg/ffmpeg"
)

// TestFormatICYMetadataOmitsPositionAfterFirstFrame verifies recurring ICY
// blocks do not carry POSITION, which would reset client playhead clocks.
func TestFormatICYMetadataOmitsPositionAfterFirstFrame(t *testing.T) {
	song := &ffmpeg.Metadata{Title: "Track", Artist: "Artist"}
	first := FormatICYMetadata(song, 125000, true)
	if !strings.Contains(first, "POSITION=") {
		t.Fatalf("first frame metadata = %q, want POSITION", first)
	}
	next := FormatICYMetadata(song, 130000, false)
	if strings.Contains(next, "POSITION=") {
		t.Fatalf("recurring metadata = %q, want POSITION omitted", next)
	}
}

// TestFormatICYMetadataIncludesDuration puts playable length on the ICY
// sidecar so UIs can size the progress bar without reading TLEN from MPEG.
func TestFormatICYMetadataIncludesDuration(t *testing.T) {
	song := &ffmpeg.Metadata{Title: "Track", Artist: "Artist", Duration: 180 * time.Second}
	got := FormatICYMetadata(song, 0, true)
	if !strings.Contains(got, "DURATION='180000'") {
		t.Fatalf("ICY payload = %q, want DURATION='180000'", got)
	}
}

// TestFormatICYStreamTitle verifies StreamTitle quoting and that empty
// artist/title produce an empty payload (a 0-length metadata block).
func TestFormatICYStreamTitle(t *testing.T) {
	got := FormatICYStreamTitle("Linksmučiai", "O, Meile")
	want := "StreamTitle='Linksmučiai - O, Meile';"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	if FormatICYStreamTitle("", "") != "" {
		t.Fatal("empty tags should produce empty payload")
	}
}

// TestEncodeICYBlockEmpty verifies that an empty title is a single 0x00
// length byte with no padded units.
func TestEncodeICYBlockEmpty(t *testing.T) {
	got := encodeICYBlock("")
	if !bytes.Equal(got, []byte{0}) {
		t.Fatalf("empty block = %v, want [0]", got)
	}
}

// TestICYWriterInsertsMetadataAtInterval verifies that after interval audio
// bytes the writer emits a StreamTitle block, then continues the audio.
func TestICYWriterInsertsMetadataAtInterval(t *testing.T) {
	var buf bytes.Buffer
	payload := FormatICYStreamTitle("", "O, Meile")
	w := newICYWriter(&buf, 8, func() string { return payload }, nil)
	if _, err := w.Write([]byte("12345678ABCD")); err != nil {
		t.Fatal(err)
	}
	out := buf.Bytes()
	if string(out[:8]) != "12345678" {
		t.Fatalf("audio prefix = %q, want 12345678", out[:8])
	}
	block := encodeICYBlock(payload)
	got := out[8 : 8+len(block)]
	if !bytes.Equal(got, block) {
		t.Fatalf("metadata = %q, want %q", got, block)
	}
	if string(out[8+len(block):]) != "ABCD" {
		t.Fatalf("audio suffix = %q, want ABCD", out[8+len(block):])
	}
}

// TestICYWriterRepeatsEmptyWhenUnchanged verifies that a second interval
// with the same title is a 0-length block instead of repeating StreamTitle.
func TestICYWriterRepeatsEmptyWhenUnchanged(t *testing.T) {
	var buf bytes.Buffer
	payload := FormatICYStreamTitle("", "O, Meile")
	w := newICYWriter(&buf, 4, func() string { return payload }, nil)
	if _, err := w.Write([]byte("abcdefgh")); err != nil {
		t.Fatal(err)
	}
	out := buf.Bytes()
	first := encodeICYBlock(payload)
	if !bytes.Equal(out[4:4+len(first)], first) {
		t.Fatal("first metadata should carry StreamTitle")
	}
	secondAt := 4 + len(first) + 4
	if out[secondAt] != 0 {
		t.Fatalf("unchanged second metadata byte = %d, want 0", out[secondAt])
	}
}

// TestICYWriterSkipsLeadingMetadataOnNewConnection verifies the first Write on
// a new body does not prepend a metadata block before audio bytes.
func TestICYWriterSkipsLeadingMetadataOnNewConnection(t *testing.T) {
	var generation atomic.Uint64
	generation.Store(1)
	var buf bytes.Buffer
	w := newICYWriter(&buf, 100, func() string {
		return FormatICYStreamTitle("", "First Song")
	}, generation.Load)
	if _, err := w.Write([]byte("audio-start")); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(buf.Bytes(), []byte("StreamTitle")) {
		t.Fatalf("new connection body = %q, want audio without leading metadata", buf.Bytes())
	}
	if buf.String() != "audio-start" {
		t.Fatalf("audio prefix = %q, want audio-start", buf.Bytes())
	}
}

// TestICYWriterGenerationChangeWaitsForMetaint verifies a metadata generation
// bump does not insert a block before the next metaint boundary.
func TestICYWriterGenerationChangeWaitsForMetaint(t *testing.T) {
	var generation atomic.Uint64
	var buf bytes.Buffer
	current := FormatICYStreamTitle("", "First Song")
	w := newICYWriter(&buf, 8, func() string { return current }, generation.Load)
	if _, err := w.Write(bytes.Repeat([]byte("a"), 8)); err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(buf.Bytes(), []byte("StreamTitle='First Song'")) {
		t.Fatalf("first metadata = %q, want First Song", buf.Bytes())
	}
	current = FormatICYStreamTitle("", "Next Song")
	generation.Add(1)
	if _, err := w.Write([]byte("bbbbb")); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(buf.Bytes(), []byte("StreamTitle='Next Song'")) {
		t.Fatalf("metadata = %q, want no mid-stream block after generation bump", buf.Bytes())
	}
	if _, err := w.Write(bytes.Repeat([]byte("b"), 3)); err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(buf.Bytes(), []byte("StreamTitle='Next Song'")) {
		t.Fatalf("metadata = %q, want Next Song at metaint boundary", buf.Bytes())
	}
}
