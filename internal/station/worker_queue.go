package station

import (
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"time"

	"github.com/jgilman1337/goradio/internal/player"
	"github.com/jgilman1337/goradio/internal/queue"
	"github.com/jgilman1337/goradio/pkg/stream"
)

// queuePollInterval is how often idle queue workers re-check for work.
const queuePollInterval = 100 * time.Millisecond

// Start launches the station's queue and stream workers.
func (s *Station) Start() {
	// A station without stream settings cannot encode; leave workers unstarted.
	if s.Manifest == nil || s.Manifest.AudioStream == nil {
		return
	}

	s.startOnce.Do(func() {
		// Build queue and HTTP stream once so all workers share them.
		s.Queue = NewQueueFromManifest(s.Manifest)
		s.Stream = newHTTPStream(s.Manifest, s.Playhead, s.Logger)
		s.stop = make(chan struct{})

		s.wg.Add(3)
		go s.runQueueFiller()
		go s.runQueueWorker()
		go s.runStreamWorker()
	})
}

// Stop shuts down the station's background workers and disconnects stream clients.
func (s *Station) Stop() {
	s.stopOnce.Do(func() {
		// Closing stop unblocks the worker select loops.
		if s.stop != nil {
			close(s.stop)
		}
	})
	s.wg.Wait()
	if s.Stream != nil {
		s.Stream.Close()
	}
	// Drop websocket subscribers after workers stop so they cannot race
	// NotifyPlaying onto a closed hub channel.
	s.closePlayingSubs()
}

// runQueueFiller keeps the next-song queue topped up in the background.
func (s *Station) runQueueFiller() {
	defer s.wg.Done()

	logger := s.Logger.With("worker", "queue-filler")

	for {
		select {
		case <-s.stop:
			return
		default:
			// Keep filling; stop is checked every loop, not only on sleep.
		}

		// Sleep when the upcoming queue is already full, but still scan so
		// deleted files are dropped and new files can be picked on the next gap.
		if s.Queue.NextSongs.IsFull() {
			dropped, err := s.Queue.ReconcileLibrary()
			if dropped {
				s.NotifyPlaying()
			}
			if err != nil && !errors.Is(err, queue.ErrNoSongs) && !errors.Is(err, queue.ErrTooFewSongs) {
				logger.Error("failed to scan library", "error", err)
			}
			time.Sleep(queuePollInterval)
			continue
		}

		if err := s.Queue.LoadNext(); err != nil {
			// Empty or undersized libraries are retried; other errors are logged.
			if !errors.Is(err, queue.ErrNoSongs) && !errors.Is(err, queue.ErrTooFewSongs) {
				logger.Error("failed to load next song", "error", err)
			}
			time.Sleep(queuePollInterval)
			continue
		}
		// Upcoming queue membership changed; push now-playing to websocket clients.
		s.NotifyPlaying()
	}
}

// runQueueWorker starts the first song and advances when the playhead is empty.
func (s *Station) runQueueWorker() {
	defer s.wg.Done()

	logger := s.Logger.With("worker", "queue")

	// Load and play the first track so the station is not silent after Start.
	if err := s.Queue.LoadNext(); err != nil {
		if !errors.Is(err, queue.ErrNoSongs) && !errors.Is(err, queue.ErrTooFewSongs) {
			logger.Error("failed to load first song", "error", err)
		}
	} else if err := s.Queue.Play(s.Playhead); err != nil {
		if !errors.Is(err, queue.ErrNoSongs) && !errors.Is(err, queue.ErrTooFewSongs) {
			logger.Error("failed to start playback", "error", err)
		}
	} else {
		logger.Info("now playing", "song", s.Queue.CurrentSongPath())
	}

	ticker := time.NewTicker(queuePollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-s.stop:
			// Station.Stop closed the worker channel.
			return
		case <-ticker.C:
			s.maintainQueue(logger)
		}
	}
}

// maintainQueue starts the next song when the playhead has nothing current.
func (s *Station) maintainQueue(logger *slog.Logger) {
	// The stream worker owns song-end advance; this only recovers a gap.
	if s.Queue.HasCurrentSong() {
		return
	}

	if err := s.Queue.LoadNext(); err != nil {
		if !errors.Is(err, queue.ErrNoSongs) && !errors.Is(err, queue.ErrTooFewSongs) {
			logger.Error("failed to load song", "error", err)
		}
		return
	}
	if err := s.Queue.Play(s.Playhead); err != nil {
		if !errors.Is(err, queue.ErrNoSongs) && !errors.Is(err, queue.ErrTooFewSongs) {
			logger.Error("failed to start playback", "error", err)
		}
		return
	}
	logger.Info("now playing", "song", s.Queue.CurrentSongPath())
}

// newHTTPStream builds the listener-facing stream with Icecast-style headers.
func newHTTPStream(manifest *Manifest, playhead *player.Playhead, logger *slog.Logger) *stream.HTTPStream {
	bitrate := manifest.AudioStream.Bitrate.Bitrate2Int()
	sampleRate := manifest.AudioStream.SampleRate.SampleRate2Int()
	headers := map[string]string{
		"Content-Type":   manifest.AudioStream.Format.MimeType(),
		"Connection":     "Close",
		"Cache-Control":  "no-cache, no-store",
		"Expires":        "0",
		"Pragma":         "no-cache",
		"Server":         "goradio 1.0.0-indev",
		"icy-name":       manifest.DisplayName,
		"icy-genre":      manifest.Genre,
		"icy-br":         strconv.Itoa(bitrate),
		"icy-pub":        "0",
		"ice-audio-info": fmt.Sprintf("bitrate=%d;channels=2;samplerate=%d", bitrate, sampleRate),
	}
	if manifest.Description != "" {
		headers["icy-description"] = manifest.Description
	}
	return stream.NewHTTPStream(stream.HTTPConfig{
		BitrateKbps:   bitrate,
		Format:        manifest.AudioStream.Format,
		QueueDuration: 2 * time.Second,
		Headers:       headers,
		OnClientCountChange: func(previous, current int) {
			// Log every listener count transition at debug level.
			logger.Debug("listener count changed", "previous", previous, "current", current)
			// Register only zero-to-one and one-to-zero transitions with the
			// shared playhead; additional listeners do not alter playback.
			if previous == 0 && current == 1 {
				playhead.AddListener()
			}
			if previous == 1 && current == 0 {
				playhead.RemoveListener()
			}
		},
	})
}
