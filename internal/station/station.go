package station

import (
	"log/slog"

	"github.com/jgilman1337/goradio/internal/player"
)

// Station contains the state owned by one station.
//
// The station is intentionally a container rather than just a playhead.
// Future station-owned state, such as encoders and listeners, belongs here.
type Station struct {
	// ID uniquely identifies this station in the station store.
	ID string

	// Logger is scoped with the station ID for station-level diagnostics.
	Logger *slog.Logger

	// Playhead is the shared logical playback position for this station.
	Playhead *player.Playhead

	// Manifest is the manifest for the station.
	Manifest *Manifest
}
