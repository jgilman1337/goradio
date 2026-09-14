package station

import (
	"io"
	"sync"
	"time"

	"github.com/jgilman1337/goradio/internal/player"
	"github.com/jgilman1337/goradio/internal/queue"
	"github.com/jgilman1337/goradio/pkg/ffmpeg"
)

// encoderWarmLead is how long before the current song ends the stream worker
// starts FFmpeg on the next queued track.
const encoderWarmLead = 5 * time.Second

// encoderWarmup holds a background FFmpeg open for the upcoming song.
type encoderWarmup struct {
	// mu protects path, reader, err, and opening.
	mu sync.Mutex
	// path is the filesystem path being opened; empty when idle.
	path string
	// reader is the warmed encoder; nil until open completes or on failure.
	reader io.ReadCloser
	// err is the OpenAudio result when opening finishes.
	err error
	// opening is true while a warm goroutine is running.
	opening bool
}

// clear closes any warmed encoder and returns to the idle state.
func (w *encoderWarmup) clear() {
	if w == nil {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	w.resetLocked()
}

// resetLocked drops warmed state. The caller must hold mu.
func (w *encoderWarmup) resetLocked() {
	if w.reader != nil {
		_ = w.reader.Close()
	}
	w.path = ""
	w.reader = nil
	w.err = nil
	w.opening = false
}

// releaseLocked clears staging without closing reader. The caller must hold mu
// and takes ownership of any staged reader.
func (w *encoderWarmup) releaseLocked() {
	w.path = ""
	w.reader = nil
	w.err = nil
	w.opening = false
}

// start launches OpenAudio for path when not already warming that song.
func (w *encoderWarmup) start(s *Station, m *mount, song *queue.Song, path string) {
	if w == nil || s == nil || m == nil || song == nil || path == "" {
		return
	}
	w.mu.Lock()
	if w.path == path && (w.opening || w.reader != nil || w.err != nil) {
		w.mu.Unlock()
		return
	}
	w.resetLocked()
	w.path = path
	w.opening = true
	w.mu.Unlock()

	opts := m.transcodeOptions()
	go func() {
		reader, err := ffmpeg.OpenAudio(song, opts)
		w.mu.Lock()
		defer w.mu.Unlock()
		if w.path != path {
			if reader != nil {
				_ = reader.Close()
			}
			return
		}
		w.opening = false
		w.reader = reader
		w.err = err
	}()
}

// adopt returns a warmed encoder when path matches the staged song. It blocks
// until opening finishes or stop closes. The second return is false when no
// warm staging existed for path.
func (w *encoderWarmup) adopt(path string, stop <-chan struct{}) (io.ReadCloser, error, bool) {
	if w == nil || path == "" {
		return nil, nil, false
	}
	for {
		w.mu.Lock()
		if w.path != path {
			w.mu.Unlock()
			return nil, nil, false
		}
		if !w.opening {
			reader := w.reader
			err := w.err
			w.releaseLocked()
			w.mu.Unlock()
			return reader, err, true
		}
		w.mu.Unlock()
		select {
		case <-stop:
			return nil, nil, false
		case <-time.After(10 * time.Millisecond):
		}
	}
}

// maybeWarmNextEncoder starts FFmpeg on the next queued song during the final
// encoderWarmLead of the current track.
func (s *Station) maybeWarmNextEncoder(warm *encoderWarmup, m *mount, currentPath string) {
	if s == nil || warm == nil || m == nil || s.Playhead == nil || s.Queue == nil {
		return
	}
	if m.stream == nil || (m.stream.ClientCount() == 0 && s.clockDriverName() != m.name) {
		warm.clear()
		return
	}
	if !s.Playhead.Playing() {
		warm.clear()
		return
	}
	remaining := s.Playhead.Remaining()
	if player.IsNilRemaining(remaining) || remaining > encoderWarmLead {
		warm.clear()
		return
	}
	next := s.Queue.PeekNext()
	if next == nil {
		warm.clear()
		return
	}
	path := songPath(next)
	if path == "" || path == currentPath {
		return
	}
	warm.start(s, m, next, path)
}

// openSongEncoder returns a warmed FFmpeg reader when available, otherwise
// opens the song synchronously. startOffset is how far into the audible
// window to begin, matching the shared playhead for late-joining mounts.
func (s *Station) openSongEncoder(warm *encoderWarmup, m *mount, song *queue.Song, path string, startOffset time.Duration) (io.ReadCloser, error) {
	opts := m.transcodeOptions()
	opts.StartOffset = startOffset
	if startOffset == 0 {
		if reader, err, ok := warm.adopt(path, s.stop); ok {
			return reader, err
		}
	}
	return ffmpeg.OpenAudio(song, opts)
}
