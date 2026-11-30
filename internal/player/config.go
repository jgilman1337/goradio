package player

import (
	"log/slog"
	"time"

	"github.com/jgilman1337/goradio/internal/logger"
)

// defaultPauseAfter is the idle grace period used by DefaultConfig.
const defaultPauseAfter = 5 * time.Second

// Config controls a Playhead.
type Config struct {
	// InitialPosition is the source position at which the playhead starts.
	InitialPosition time.Duration

	// TotalLength is the total duration of the current song. A zero value
	// means that the duration is unknown.
	TotalLength time.Duration

	// PauseAfter is the idle grace period after the last listener leaves.
	// Zero pauses immediately. A negative value disables idle pausing.
	PauseAfter time.Duration

	// SkipAfterIdle advances to the next song when the first listener returns
	// after the station has had nobody connected for at least this long.
	// Zero disables that skip. It has no effect when PauseAfter is negative,
	// because the station keeps playing with zero listeners.
	SkipAfterIdle time.Duration

	// Logger receives the position when an idle playhead pauses. If nil,
	// logging is disabled.
	Logger *slog.Logger

	// OnPause is called after an idle pause, with the saved source position.
	// Station.Build wraps this to NotifyPlaying for websocket clients.
	OnPause func(position time.Duration)

	// OnResume is called when the playhead starts advancing again.
	// Station.Build wraps this to NotifyPlaying for websocket clients.
	OnResume func(position time.Duration)

	// OnSong is called when a song starts, including the first Rewind.
	// Station.Build wraps this to NotifyPlaying for websocket clients.
	OnSong func(totalLength time.Duration)

	// Clock is optional and primarily useful for deterministic tests.
	Clock Clock

	// PublishDriven advances Position only through Advance while running,
	// not wall-clock elapsed time. Broadcast stations use this so /playing
	// tracks audio published to listeners instead of running ahead during
	// encoder startup or pacing gaps.
	PublishDriven bool
}

// DefaultConfig returns the standard playhead configuration.
//
// The default configuration pauses a station five seconds after its final
// listener disconnects and uses the process-wide logger and system clock.
func DefaultConfig() Config {
	return Config{
		InitialPosition: 0,
		TotalLength:     0,
		PauseAfter:      defaultPauseAfter,
		Logger:          logger.Get(),
		Clock:           systemClock{},
	}
}
