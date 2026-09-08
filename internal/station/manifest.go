package station

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/go-playground/validator/v10"
	"github.com/go-viper/mapstructure/v2"
	"github.com/jgilman1337/goradio/pkg/imagemagick"
	"go.yaml.in/yaml/v4"
)

const defaultWH = 512

// MapStructure is a manifest represented as a string-keyed map.
type MapStructure map[string]any

// Manifest represents the manifest for a station. It defines the station's configuration and metadata.
type Manifest struct {
	// ID is the unique identifier for the station.
	ID string `json:"id" yaml:"id" mapstructure:"id" validate:"required"`
	// DisplayName is the name of the station as it should be displayed to the user.
	DisplayName string `json:"display_name" yaml:"display_name" mapstructure:"display_name"`
	// Description is a short description of the station.
	Description string `json:"description" yaml:"description" mapstructure:"description"`
	// Genre is the genre of the station.
	Genre string `json:"genre" yaml:"genre" mapstructure:"genre"`
	// RootDataDir is the root directory for the station's backing audio files.
	RootDataDir string `json:"root_data_dir" yaml:"root_data_dir" mapstructure:"root_data_dir" validate:"required"`
	// FallbackArtwork is the artwork to use if no artwork is found for the station.
	Artwork *Artwork `json:"artwork" yaml:"artwork" mapstructure:"artwork" validate:"required"`
	// AudioStream is the audio stream for the station.
	AudioStream *AudioStream `json:"audio_streams" yaml:"audio_streams" mapstructure:"audio_streams" validate:"required"`
	// Queues is the queue information for the station.
	Queues *Queues `json:"queues" yaml:"queues" mapstructure:"queues" validate:"required"`
}

// Artwork is the artwork for the station. This struct also controls the songs' artwork.
type Artwork struct {
	// FallbackPath is the path to the fallback artwork.
	FallbackPath string `json:"fallback_path" yaml:"fallback_path" mapstructure:"fallback_path"`
	// Width is the width of the artwork.
	Width int `json:"width" yaml:"width" mapstructure:"width"`
	// Height is the height of the artwork.
	Height int `json:"height" yaml:"height" mapstructure:"height"`

	// fallbackBytes is the fallback artwork as a byte slice (inferred from the extension).
	// It is set by the applyDefaults function.
	fallbackBytes []byte
	// format is the format of the artwork (inferred from the extension).
	// It is set by the applyDefaults function.
	format imagemagick.Format
}

// AudioStream is the audio stream for the station.
type AudioStream struct {
	// Format is the format of the audio stream.
	Format Format `json:"format" yaml:"format" mapstructure:"format"`
	// Bitrate is the bitrate of the audio stream.
	Bitrate Bitrate `json:"bitrate" yaml:"bitrate" mapstructure:"bitrate"`
	// SampleRate is the sample rate of the audio stream.
	SampleRate SampleRate `json:"sample_rate" yaml:"sample_rate" mapstructure:"sample_rate"`
}

// Queues contains the song queue information for the station.
type Queues struct {
	// PrevQueueSize is the size of the previous queue.
	PrevQueueSize int `json:"prev_queue_size" yaml:"prev_queue_size" mapstructure:"prev_queue_size"`
	// NextQueueSize is the size of the next queue.
	NextQueueSize int `json:"next_queue_size" yaml:"next_queue_size" mapstructure:"next_queue_size"`
}

// LoadManifest loads a manifest from a map structure.
func LoadManifest(data MapStructure) (*Manifest, error) {
	return loadManifest(data, "")
}

// LoadManifestFromYaml loads a manifest from a YAML file.
func LoadManifestFromYaml(path string) (*Manifest, error) {
	// Read the YAML file.
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	// Unmarshal the YAML file into a map structure.
	structure := MapStructure{}
	if err := yaml.Unmarshal(data, &structure); err != nil {
		return nil, err
	}

	return loadManifest(structure, filepath.Dir(path))
}

// loadManifest loads a manifest from a map structure.
func loadManifest(data MapStructure, baseDir string) (*Manifest, error) {
	// Create a new manifest and decode the map structure into it.
	manifest := &Manifest{}
	decoder, err := mapstructure.NewDecoder(&mapstructure.DecoderConfig{
		Result:  manifest,
		TagName: "mapstructure",
	})
	if err != nil {
		return nil, err
	}
	if err := decoder.Decode(data); err != nil {
		return nil, err
	}

	// Resolve the fallback path if it is relative.
	if manifest.Artwork != nil && manifest.Artwork.FallbackPath != "" &&
		baseDir != "" && !filepath.IsAbs(manifest.Artwork.FallbackPath) {
		manifest.Artwork.FallbackPath = filepath.Join(
			baseDir,
			manifest.Artwork.FallbackPath,
		)
	}
	if manifest.RootDataDir != "" &&
		baseDir != "" && !filepath.IsAbs(manifest.RootDataDir) {
		manifest.RootDataDir = filepath.Join(baseDir, manifest.RootDataDir)
	}

	// Apply the defaults.
	if err := applyDefaults(manifest); err != nil {
		return nil, err
	}

	// Validate the manifest after defaults have been applied.
	validate := validator.New()
	if err := validate.Struct(manifest); err != nil {
		return nil, err
	}

	// Return the manifest.
	return manifest, nil
}

// applyDefaults applies the defaults to the manifest.
func applyDefaults(manifest *Manifest) error {
	// Apply the defaults for the manifest.
	if manifest.DisplayName == "" {
		manifest.DisplayName = manifest.ID
	}
	if manifest.Description == "" {
		manifest.Description = "This station has no description"
	}
	if manifest.Genre == "" {
		manifest.Genre = "Unknown"
	}

	// Apply the defaults for the audio stream.
	// AudioStream is required so the nil check is mainly for correctness.
	if manifest.AudioStream != nil {
		if manifest.AudioStream.Format == "" {
			manifest.AudioStream.Format = DefaultFormat
		}
		if manifest.AudioStream.Bitrate == "" {
			manifest.AudioStream.Bitrate = DefaultBitrate
		}
		if manifest.AudioStream.SampleRate == "" {
			manifest.AudioStream.SampleRate = DefaultSampleRate
		}
	}

	// Apply the defaults for the artwork.
	// Artwork is required so the nil check is mainly for correctness.
	if manifest.Artwork != nil {
		//Set the default width and height.
		if manifest.Artwork.Width == 0 {
			manifest.Artwork.Width = defaultWH
		} else if manifest.Artwork.Width < 0 {
			return fmt.Errorf("station: artwork width must not be negative")
		}
		if manifest.Artwork.Height == 0 {
			manifest.Artwork.Height = defaultWH
		} else if manifest.Artwork.Height < 0 {
			return fmt.Errorf("station: artwork height must not be negative")
		}

		// Apply the fallback artwork.
		if manifest.Artwork.FallbackPath != "" {
			format, err := imagemagick.FormatFromFilename(manifest.Artwork.FallbackPath)
			if err != nil {
				return err
			}
			manifest.Artwork.format = format

			// Convert the fallback artwork to the desired format.
			manifest.Artwork.fallbackBytes, err = imagemagick.Convert(
				manifest.Artwork.FallbackPath,
				manifest.Artwork.format,
				manifest.Artwork.Width,
				manifest.Artwork.Height,
			)
			if err != nil {
				return err
			}
		} else {
			// Get a single character from the display name.
			displayName := []rune(manifest.DisplayName)
			if len(displayName) == 0 {
				return fmt.Errorf("station: display name must not be empty")
			}

			// Generate a wordmark instead.
			opts := imagemagick.DefaultGenerateWordmarkOptions()
			opts.SquareSize = max(manifest.Artwork.Width, manifest.Artwork.Height)
			wordmark, err := imagemagick.GenerateWordmark(string(displayName[0]), opts)
			if err != nil {
				return err
			}

			manifest.Artwork.fallbackBytes = wordmark
			manifest.Artwork.format = opts.Format
		}

		// Apply the defaults for the queues.
		// We ensure that the queue sizes are positive.
		if manifest.Queues != nil {
			if manifest.Queues.PrevQueueSize <= 0 {
				manifest.Queues.PrevQueueSize = 10
			}
			if manifest.Queues.NextQueueSize <= 0 {
				manifest.Queues.NextQueueSize = 10
			}
		}
	}

	return nil
}
