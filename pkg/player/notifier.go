package player

import "time"

// notifyListenerChange logs a listener transition and source position when
// logging is enabled.
func (p *Playhead) notifyListenerChange(event string, listeners int, position, totalLength, remaining time.Duration) {
	if p.logger != nil {
		args := []any{
			"station", p.stationID,
			"event", event,
			"listeners", listeners,
			"position", position,
		}
		if totalLength != 0 {
			args = append(args, "totalLength", totalLength, "remaining", remaining)
		}
		p.logger.Debug("playhead listener change", args...)
	}
}

// notifyPaused emits the configured pause log and callback outside the mutex.
func (p *Playhead) notifyPaused(position, totalLength, remaining time.Duration) {
	// Notifications happen without p.mu held, allowing callbacks to inspect
	// the playhead or perform other work safely.
	if p.logger != nil {
		args := []any{"station", p.stationID, "position", position}
		if totalLength != 0 {
			args = append(args, "totalLength", totalLength, "remaining", remaining)
		}
		p.logger.Debug("playhead paused", args...)
	}
	if p.onPause != nil {
		p.onPause(position)
	}
}

// notifyResumed logs a transition from paused to playing when logging is
// enabled.
func (p *Playhead) notifyResumed(position, totalLength, remaining time.Duration) {
	if p.logger != nil {
		args := []any{"station", p.stationID, "position", position}
		if totalLength != 0 {
			args = append(args, "totalLength", totalLength, "remaining", remaining)
		}
		p.logger.Debug("playhead resumed", args...)
	}
}

// notifyRewound logs the start of a newly selected song when logging is
// enabled.
func (p *Playhead) notifyRewound(totalLength time.Duration) {
	if p.logger != nil {
		p.logger.Debug(
			"playhead rewound",
			"station", p.stationID,
			"position", time.Duration(0),
			"totalLength", totalLength,
		)
	}
}
