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
			// A loaded filler song is a new queue item, so listeners see it now.
			if err := s.Queue.LoadFiller(); err != nil && !queue.IsRetryableLibraryError(err) {
				logger.Error("failed to load filler", "error", err)
			} else if err == nil {
				// Filler landed in the next queue. Push it to open players.
				s.NotifyPlayingEvent(PlayingEventQueueUpdate)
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
		// A library song already on the playhead is only a bridge. Drop it
		// as soon as a plugin item is queued so listeners hear that item.
		s.skipPlayingFiller(logger)
		s.NotifyPlayingEvent(PlayingEventQueueUpdate)
	}
}

// skipPlayingFiller promotes a queued plugin song when library filler is current.
// A plugin song that is already playing is left alone. It returns true when
// the playhead moved.
func (s *Station) skipPlayingFiller(logger *slog.Logger) bool {
	current := s.Queue.Current()
	// Nothing is playing, or the current song is already from a plugin.
	if current == nil || current.Plugin {
		return false
	}
	next := s.Queue.PeekNext()
	// The upcoming song has to be the plugin item we just queued.
	if next == nil || !next.Plugin {
		return false
	}
	// The stream worker advances under the same lock when a song ends.
	s.advanceMu.Lock()
	defer s.advanceMu.Unlock()
	current = s.Queue.Current()
	// The stream may have moved off the filler while we waited for the lock.
	if current == nil || current.Plugin {
		return false
	}
	next = s.Queue.PeekNext()
	if next == nil || !next.Plugin {
		return false
	}
	s.armSongEvent(PlayingEventSongSkip)
	if err := s.Queue.Play(s.Playhead); err != nil {
		s.disarmSongEvent()
		logger.Error("failed to skip filler", "error", err)
		return false
	}
	if s.plugins != nil {
		s.plugins.NoteCurrent(s.Queue.Current())
	}
	logger.Info("now playing", "song", s.Queue.CurrentSongPath())
	return true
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
