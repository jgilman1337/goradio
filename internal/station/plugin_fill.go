package station

import (
	"log/slog"

	"github.com/jgilman1337/goradio/internal/queue"
)

// runPluginFiller keeps plugin items in the next queue and holds one library
// song there only while nothing from a plugin is ready.
func (s *Station) runPluginFiller(logger *slog.Logger) {
	for {
		select {
		case <-s.stop:
			return
		default:
		}

		s.pullReadyPlugins(logger)
		// One library song bridges the gap when the ready queue is empty.
		if s.Queue.HasCurrentSong() && s.Queue.NextSongs.IsEmpty() {
			if err := s.Queue.LoadFiller(); err != nil && !queue.IsRetryableLibraryError(err) {
				logger.Error("failed to load filler", "error", err)
			}
		}

		select {
		case <-s.stop:
			return
		case <-s.fillWake:
		}
	}
}

// pullReadyPlugins moves buffered plugin songs into the station next queue.
func (s *Station) pullReadyPlugins(logger *slog.Logger) {
	for s.Queue.AcceptsPlugin() {
		song := s.plugins.TakeReady()
		if song == nil {
			return
		}
		if err := s.Queue.EnqueuePlugin(song); err != nil {
			s.plugins.Restore(song)
			logger.Error("failed to enqueue plugin song", "error", err)
			return
		}
		s.NotifyPlaying()
	}
}

// startPluginOrFiller puts a ready plugin song on the playhead, or one library
// song when nothing has buffered yet.
func (s *Station) startPluginOrFiller(logger *slog.Logger) {
	s.pullReadyPlugins(logger)
	if s.Queue.PeekNext() == nil {
		if err := s.Queue.LoadFiller(); err != nil {
			if !queue.IsRetryableLibraryError(err) {
				logger.Error("failed to load filler", "error", err)
			}
			return
		}
	}
	if err := s.Queue.Play(s.Playhead); err != nil {
		if !queue.IsRetryableLibraryError(err) && err != queue.ErrNoNextSong {
			logger.Error("failed to start playback", "error", err)
		}
		return
	}
	if s.plugins != nil {
		s.plugins.NoteCurrent(s.Queue.Current())
	}
	logger.Info("now playing", "song", s.Queue.CurrentSongPath())
	s.NotifyFillNext()
}
