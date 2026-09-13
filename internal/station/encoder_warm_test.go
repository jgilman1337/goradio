package station

import (
	"io"
	"strings"
	"testing"
)

type warmReadCloser struct {
	io.Reader
	closed bool
}

func (w *warmReadCloser) Close() error {
	w.closed = true
	return nil
}

// TestEncoderWarmupAdoptReturnsStagedReader verifies adopt hands off a ready reader.
func TestEncoderWarmupAdoptReturnsStagedReader(t *testing.T) {
	staged := &warmReadCloser{Reader: strings.NewReader("ok")}
	w := &encoderWarmup{
		path:   "next.mp3",
		reader: staged,
	}
	reader, err, ok := w.adopt("next.mp3", nil)
	if !ok || err != nil {
		t.Fatalf("adopt() = (%v, %v, %v), want reader, nil, true", reader, err, ok)
	}
	if reader == nil {
		t.Fatal("adopt reader = nil")
	}
	if staged.closed {
		t.Fatal("adopt closed staged reader before handoff")
	}
	buf := make([]byte, 2)
	if n, readErr := reader.Read(buf); n != 2 || readErr != nil || string(buf) != "ok" {
		t.Fatalf("Read after adopt = (%d, %v, %q), want 2, nil, ok", n, readErr, string(buf))
	}
}

// TestEncoderWarmupAdoptRejectsOtherPath verifies adopt ignores another song.
func TestEncoderWarmupAdoptRejectsOtherPath(t *testing.T) {
	w := &encoderWarmup{
		path:   "next.mp3",
		reader: &warmReadCloser{Reader: strings.NewReader("ok")},
	}
	if _, _, ok := w.adopt("other.mp3", nil); ok {
		t.Fatal("adopt other path = true, want false")
	}
}

// TestEncoderWarmupClearDropsState verifies clear closes and resets staging.
func TestEncoderWarmupClearDropsState(t *testing.T) {
	w := &encoderWarmup{
		path:   "next.mp3",
		reader: &warmReadCloser{Reader: strings.NewReader("ok")},
	}
	w.clear()
	if w.path != "" || w.reader != nil {
		t.Fatal("clear did not reset warmup")
	}
}
