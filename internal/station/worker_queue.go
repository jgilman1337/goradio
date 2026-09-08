package station

import (
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"time"

	"github.com/jgilman1337/goradio/internal/queue"
	"github.com/jgilman1337/goradio/pkg/stream"
)

const queuePollInterval = 100 * time.Millisecond

// Start launches the station's queue and stream workers.
func (s *Station) Start() {
	if s.Manifest == nil || s.Manifest.AudioStream == nil {
		return
	}

	s.startOnce.Do(func() {
		s.Queue = NewQueueFromManifest(s.Manifest)
		s.Stream = newHTTPStream(s.Manifest)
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

func newHTTPStream(manifest *Manifest) *stream.HTTPStream {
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
		BitrateKbps: bitrate,
		Format:      manifest.AudioStream.Format,
		Headers:     headers,
	})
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
		}

		if s.Queue.NextSongs.IsFull() {
			time.Sleep(queuePollInterval)
			continue
		}

		if err := s.Queue.LoadNext(); err != nil {
			if !errors.Is(err, queue.ErrNoSongs) {
				logger.Error("failed to load next song", "error", err)
			}
			time.Sleep(queuePollInterval)
			continue
		}
		// Upcoming queue membership changed; push now-playing to websocket clients.
		s.NotifyPlaying()
	}
}

func (s *Station) runQueueWorker() {
	defer s.wg.Done()

	logger := s.Logger.With("worker", "queue")

	if err := s.Queue.LoadNext(); err != nil {
		logger.Error("failed to load first song", "error", err)
	} else if err := s.Queue.Play(s.Playhead); err != nil {
		logger.Error("failed to start playback", "error", err)
	} else {
		logger.Info("now playing", "song", s.Queue.CurrentSongPath())
	}

	ticker := time.NewTicker(queuePollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-s.stop:
			return
		case <-ticker.C:
			s.maintainQueue(logger)
		}
	}
}

func (s *Station) maintainQueue(logger *slog.Logger) {
	if s.Queue.HasCurrentSong() {
		return
	}

	if err := s.Queue.LoadNext(); err != nil {
		logger.Error("failed to load song", "error", err)
		return
	}
	if err := s.Queue.Play(s.Playhead); err != nil {
		logger.Error("failed to start playback", "error", err)
		return
	}
	logger.Info("now playing", "song", s.Queue.CurrentSongPath())
}
