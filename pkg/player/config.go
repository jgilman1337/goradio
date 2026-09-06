package player

import (
	"log/slog"
	"time"
)

const defaultPauseAfter = 5 * time.Second

// Config controls a Playhead.
type Config struct {
	// StationID identifies the station that owns the playhead and appears in
	// its diagnostic log messages.
	StationID string

	// InitialPosition is the source position at which the playhead starts.
	InitialPosition time.Duration

	// TotalLength is the total duration of the current song. A zero value
	// means that the duration is unknown.
	TotalLength time.Duration

	// PauseAfter is the idle grace period after the last listener leaves.
	// Zero pauses immediately. A negative value disables idle pausing.
	PauseAfter time.Duration

	// Logger receives the position when an idle playhead pauses. If nil,
	// logging is disabled.
	Logger *slog.Logger

	// OnPause is called after an idle pause, with the saved source position.
	OnPause func(position time.Duration)

	// Clock is optional and primarily useful for deterministic tests.
	Clock Clock
}

// DefaultConfig returns the standard playhead configuration.
//
// The default configuration pauses a station five seconds after its final
// listener disconnects and uses the process-wide default slog logger and system clock.
func DefaultConfig() Config {
	return Config{
		InitialPosition: 0,
		TotalLength:     0,
		PauseAfter:      defaultPauseAfter,
		Logger:          slog.Default(),
		Clock:           systemClock{},
	}
}
