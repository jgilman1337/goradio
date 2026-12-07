package station

import (
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/jgilman1337/goradio/internal/logger"
	"github.com/jgilman1337/goradio/internal/player"
)

// StationBuilder incrementally configures and constructs a Station.
type StationBuilder struct {
	// id is the station identifier copied onto the built Station.
	id string

	// playheadConfig is applied when Build constructs the playhead.
	playheadConfig player.Config

	// logger is attached to the station and playhead when set.
	logger *slog.Logger

	// manifest is the YAML-loaded station configuration, if any.
	manifest *Manifest
}

// NewStationBuilder creates a builder for a station with a generated ID.
func NewStationBuilder() *StationBuilder {
	// Generate a new UUID v7 for the station. This normally does not error.
	id, err := uuid.NewV7()
	if err != nil {
		panic(err)
	}

	return &StationBuilder{
		id:             id.String(),
		playheadConfig: player.DefaultConfig(),
	}
}

// NewStationBuilderFromManifest creates a builder for a station loaded from
// a YAML manifest.
func NewStationBuilderFromManifest(manifest *Manifest) *StationBuilder {
	return &StationBuilder{
		id:             manifest.ID,
		manifest:       manifest,
		playheadConfig: player.DefaultConfig(),
	}
}

// NewStationBuilderWithID creates a builder for a station with a caller-chosen id.
func NewStationBuilderWithID(id string) *StationBuilder {
	// Tests and the demo pin IDs so routes and the store stay stable.
	return &StationBuilder{
		id:             id,
		playheadConfig: player.DefaultConfig(),
	}
}

// WithLogger sets the logger used by the station and its playhead.
func (b *StationBuilder) WithLogger(logger *slog.Logger) *StationBuilder {
	b.logger = logger
	return b
}

// WithManifest sets the manifest used by the station. The ID of the station is replaced with the ID of the manifest.
func (b *StationBuilder) WithManifest(manifest *Manifest) *StationBuilder {
	// Keep the station ID aligned with the manifest so store keys match YAML.
	b.manifest = manifest
	b.id = manifest.ID
	return b
}

// WithPlayheadConfig sets the configuration owned by the station's playhead.
func (b *StationBuilder) WithPlayheadConfig(config player.Config) *StationBuilder {
	b.playheadConfig = config
	return b
}

// Build constructs a station from the builder's current settings.
// Playhead pause/resume/song callbacks always NotifyPlaying so websocket
// clients see discrete state changes. Caller-supplied callbacks still run.
func (b *StationBuilder) Build() *Station {
	config := b.playheadConfig

	// Use the builder's logger if set, otherwise use the default logger.
	if b.logger != nil {
		config.Logger = b.logger
	}
	if config.Logger == nil {
		config.Logger = logger.Get()
	}
	config.Logger = config.Logger.With("station", b.id)

	// Allocate the hub before the playhead so callbacks can notify immediately.
	current := &Station{
		ID:       b.id,
		Logger:   config.Logger,
		Manifest: b.manifest,
		playing:  newPlayingHub(),
	}

	// Wrap playhead callbacks so websocket subscribers wake on song, pause,
	// and resume without the HTTP package importing worker internals.
	onPause := config.OnPause
	onResume := config.OnResume
	onSong := config.OnSong
	config.OnPause = func(position time.Duration) {
		current.NotifyPlayingEvent(PlayingEventPause)
		if onPause != nil {
			onPause(position)
		}
	}
	config.OnResume = func(position time.Duration) {
		current.NotifyPlayingEvent(PlayingEventUnpause)
		if onResume != nil {
			onResume(position)
		}
	}
	config.OnSong = func(totalLength time.Duration) {
		current.NotifyPlayingEvent(current.songNotifyEvent())
		if onSong != nil {
			onSong(totalLength)
		}
	}

	// The stream worker advances the playhead only as audio is published.
	config.PublishDriven = true
	// Manifest idle skip overrides a zero playhead setting. Tests that pass
	// SkipAfterIdle without a manifest keep that value.
	if b.manifest != nil && b.manifest.AutoSkipIdle > 0 {
		config.SkipAfterIdle = b.manifest.AutoSkipIdle
	}

	current.Playhead = player.NewPlayheadWithConfig(config)
	return current
}
