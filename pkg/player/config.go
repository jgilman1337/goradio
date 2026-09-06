package player

import (
	"log/slog"
	"time"
)

// Config controls a Playhead.
type Config struct {
	// InitialPosition is the source position at which the playhead starts.
	InitialPosition time.Duration

	// PauseAfter is the idle grace period after the last listener leaves.
	// A zero value pauses immediately.
	PauseAfter time.Duration

	// Logger receives the position when an idle playhead pauses. If nil,
	// logging is disabled.
	Logger *slog.Logger

	// OnPause is called after an idle pause, with the saved source position.
	OnPause func(position time.Duration)

	// Clock is optional and primarily useful for deterministic tests.
	Clock Clock
}
