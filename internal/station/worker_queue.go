package station

import (
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"time"

	"github.com/jgilman1337/goradio"
	"github.com/jgilman1337/goradio/internal/queue"
	"github.com/jgilman1337/goradio/pkg/stream"
)

// queuePollInterval is how often idle queue workers re-check for work.
const queuePollInterval = 100 * time.Millisecond

// Start launches the station's queue and per-mount stream workers.
func (s *Station) Start() {
	// A station without stream settings cannot encode; leave workers unstarted.
	if s.Manifest == nil || s.Manifest.DefaultAudioStream() == nil {
		return
	}

	s.startOnce.Do(func() {
		// Build queue and HTTP mounts once so all workers share them.
		s.Queue = NewQueueFromManifest(s.Manifest)
		s.Queue.SetSongCountCallback(func(count int) {
			if count < 0 {
				count = 0
			}
			s.SongCount.Store(uint64(count))
		})
		s.mounts = s.newMounts()
		if len(s.mounts) > 0 {
			s.Stream = s.mounts[0].stream
		}
		s.stop = make(chan struct{})

		s.wg.Add(2 + len(s.mounts))
		go s.runQueueFiller()
		go s.runQueueWorker()
		for _, m := range s.mounts {
			go s.runStreamWorker(m)
		}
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
	for _, m := range s.mounts {
		if m != nil && m.stream != nil {
			m.stream.Close()
		}
	}
	if s.Stream != nil && len(s.mounts) == 0 {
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

// newMounts builds one HTTP fan-out per audio_streams entry.
func (s *Station) newMounts() []*mount {
	if s == nil || s.Manifest == nil {
		return nil
	}
	names := s.Manifest.AudioStreamNames()
	mounts := make([]*mount, 0, len(names))
	for _, name := range names {
		cfg, ok := s.Manifest.AudioStreamNamed(name)
		if !ok {
			continue
		}
		mounts = append(mounts, &mount{
			name:   name,
			config: cfg,
			stream: newHTTPStream(s, cfg),
		})
	}
	return mounts
}

// newHTTPStream builds the listener-facing stream with Icecast-style headers.
func newHTTPStream(station *Station, cfg *AudioStream) *stream.HTTPStream {
	if station == nil || cfg == nil {
		return stream.NewHTTPStream(stream.HTTPConfig{BitrateKbps: 192})
	}
	manifest := station.Manifest
	bitrate := cfg.Bitrate.Bitrate2Int()
	sampleRate := cfg.SampleRate.SampleRate2Int()
	name := manifest.DisplayName
	if cfg.DisplayName != "" && cfg.DisplayName != legacyAudioStreamName {
		name = manifest.DisplayName + " (" + cfg.DisplayName + ")"
	}
	headers := map[string]string{
		"Content-Type":   cfg.Format.MimeType(),
		"Connection":     "Close",
		"Cache-Control":  "no-cache, no-store",
		"Expires":        "0",
		"Pragma":         "no-cache",
		"Server":         "goradio " + goradio.Version,
		"icy-name":       name,
		"icy-genre":      manifest.Genre,
		"icy-br":         strconv.Itoa(bitrate),
		"icy-pub":        "0",
		"ice-audio-info": fmt.Sprintf("bitrate=%d;channels=2;samplerate=%d", bitrate, sampleRate),
	}
	if manifest.Description != "" {
		headers["icy-description"] = manifest.Description
	}
	playhead := station.Playhead
	logger := station.Logger
	return stream.NewHTTPStream(stream.HTTPConfig{
		BitrateKbps:   bitrate,
		Format:        cfg.Format,
		QueueDuration: 2 * time.Second,
		Headers:       headers,
		OnClientCountChange: func(previous, current int) {
			if logger != nil {
				logger.Debug("listener count changed",
					"stream", cfg.Name,
					"previous", previous,
					"current", current,
					"station_total", station.ListenerCount(),
				)
			}
			// Register only zero-to-one and one-to-zero transitions with the
			// shared playhead; additional listeners on this mount do not
			// alter playback. Other mounts keep the playhead running.
			if previous == 0 && current == 1 && playhead != nil {
				playhead.AddListener()
			}
			if previous == 1 && current == 0 && playhead != nil {
				playhead.RemoveListener()
			}
			station.noteListenerTotal()
		},
	})
}
