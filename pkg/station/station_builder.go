package station

import (
	"log/slog"

	"github.com/google/uuid"

	"github.com/jgilman1337/goradio/pkg/player"
)

// StationBuilder incrementally configures and constructs a Station.
type StationBuilder struct {
	id             string
	playheadConfig player.Config
	logger         *slog.Logger
}

// NewStationBuilder creates a builder for a station with id.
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

// NewStationBuilder creates a builder for a station with id.
func NewStationBuilderWithID(id string) *StationBuilder {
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

// WithPlayheadConfig sets the configuration owned by the station's playhead.
func (b *StationBuilder) WithPlayheadConfig(config player.Config) *StationBuilder {
	b.playheadConfig = config
	return b
}

// Build constructs a station from the builder's current settings.
func (b *StationBuilder) Build() *Station {
	config := b.playheadConfig

	// Use the builder's logger if set, otherwise use the default logger.
	if b.logger != nil {
		config.Logger = b.logger
	}
	if config.Logger == nil {
		config.Logger = slog.Default()
	}
	config.Logger = config.Logger.With("station", b.id)

	// Create the station with the configured playhead.
	return &Station{
		ID:       b.id,
		Logger:   config.Logger,
		Playhead: player.NewPlayheadWithConfig(config),
	}
}
