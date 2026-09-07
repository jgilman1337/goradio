package player

import "time"

// Notification callbacks intentionally run outside Playhead.mu. Playhead
// methods capture the required state before notifying, which prevents slow
// logging or callback code from blocking playback operations and avoids
// deadlocks when a callback calls back into the playhead. slog.Logger is safe
// for concurrent use; callbacks are responsible for protecting their own
// mutable state.

// notifyCreated logs the first song initialization when logging is enabled.
func (p *Playhead) notifyCreated(totalLength time.Duration) {
	if p.config.Logger != nil {
		p.config.Logger.Debug(
			"playhead created",
			"position", time.Duration(0),
			"totalLength", totalLength,
		)
	}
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
	if p.config.OnPause != nil {
		p.config.OnPause(position)
	}
}

// notifyResumed logs a transition from paused to playing when logging is
// enabled.
func (p *Playhead) notifyResumed(position, totalLength, remaining time.Duration) {
	if p.config.Logger != nil {
		args := []any{"position", position}
		if totalLength != 0 {
			args = append(args, "totalLength", totalLength, "remaining", remaining)
		}
		p.config.Logger.Debug("playhead resumed", args...)
	}
}

// notifyRewound logs the start of a newly selected song when logging is
// enabled.
func (p *Playhead) notifyRewound(totalLength time.Duration) {
	if p.config.Logger != nil {
		p.config.Logger.Debug(
			"playhead rewound",
			"position", time.Duration(0),
			"totalLength", totalLength,
		)
	}
}
