package stream

import (
	"bytes"
	"testing"
)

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

func TestEncodeICYBlockEmpty(t *testing.T) {
	got := encodeICYBlock("")
	if !bytes.Equal(got, []byte{0}) {
		t.Fatalf("empty block = %v, want [0]", got)
	}
}

func TestICYWriterInsertsMetadataAtInterval(t *testing.T) {
	var buf bytes.Buffer
	payload := FormatICYStreamTitle("", "O, Meile")
	w := newICYWriter(&buf, 8, func() string { return payload })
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

func TestICYWriterRepeatsEmptyWhenUnchanged(t *testing.T) {
	var buf bytes.Buffer
	payload := FormatICYStreamTitle("", "O, Meile")
	w := newICYWriter(&buf, 4, func() string { return payload })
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
