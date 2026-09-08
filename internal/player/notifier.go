package player

import "time"

// Notification callbacks intentionally run outside Playhead.mu. Playhead
// methods capture the required state before notifying, which prevents slow
// logging or callback code from blocking playback operations and avoids
// deadlocks when a callback calls back into the playhead. slog.Logger is safe
// for concurrent use; callbacks are responsible for protecting their own
// mutable state.

// notifyCreated logs the first song initialization when logging is enabled,
// then runs OnSong so websocket now-playing can treat Rewind as a song start.
func (p *Playhead) notifyCreated(totalLength time.Duration) {
	if p.config.Logger != nil {
		p.config.Logger.Debug(
			"playhead created",
			"position", time.Duration(0),
			"totalLength", totalLength,
		)
	}
	// First Rewind is a song start for websocket now-playing.
	p.notifySong(totalLength)
}

// notifyListenerChange logs a listener transition and source position when
// logging is enabled.
func (p *Playhead) notifyListenerChange(event string, listeners int, position, totalLength, remaining time.Duration) {
	if p.config.Logger != nil {
		args := []any{
			"event", event,
			"listeners", listeners,
			"position", position,
		}
		if totalLength != 0 {
			// Include remaining only when the song length is known.
			args = append(args, "totalLength", totalLength, "remaining", remaining)
		}
		p.config.Logger.Debug("playhead listener change", args...)
	}
}

// notifyPaused emits the configured pause log and callback outside the mutex.
func (p *Playhead) notifyPaused(position, totalLength, remaining time.Duration) {
	// Notifications happen without p.mu held, allowing callbacks to inspect
	// the playhead or perform other work safely.
	if p.config.Logger != nil {
		args := []any{"position", position}
		if totalLength != 0 {
			args = append(args, "totalLength", totalLength, "remaining", remaining)
		}
		p.config.Logger.Debug("playhead paused", args...)
	}
	// Station.Build maps this to NotifyPlaying for websocket clients.
	if p.config.OnPause != nil {
		p.config.OnPause(position)
	}
}

// notifyResumed logs a transition from paused to playing when logging is
// enabled, then runs OnResume so stations can wake websocket subscribers.
func (p *Playhead) notifyResumed(position, totalLength, remaining time.Duration) {
	if p.config.Logger != nil {
		args := []any{"position", position}
		if totalLength != 0 {
			args = append(args, "totalLength", totalLength, "remaining", remaining)
		}
		p.config.Logger.Debug("playhead resumed", args...)
	}
	// Station.Build maps this to NotifyPlaying for websocket clients.
	if p.config.OnResume != nil {
		p.config.OnResume(position)
	}
}

// notifyRewound logs the start of a newly selected song when logging is
// enabled, then runs OnSong.
func (p *Playhead) notifyRewound(totalLength time.Duration) {
	if p.config.Logger != nil {
		p.config.Logger.Debug(
			"playhead rewound",
			"position", time.Duration(0),
			"totalLength", totalLength,
		)
	}
	p.notifySong(totalLength)
}

// notifySong runs OnSong after a song is created or rewound. Logging for
// those transitions lives in notifyCreated and notifyRewound.
func (p *Playhead) notifySong(totalLength time.Duration) {
	// Optional; Station.Build always installs NotifyPlaying here.
	if p.config.OnSong != nil {
		p.config.OnSong(totalLength)
	}
}
