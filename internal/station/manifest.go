package station

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/go-playground/validator/v10"
	"github.com/go-viper/mapstructure/v2"
	"github.com/jgilman1337/goradio/pkg/atypes"
	"github.com/jgilman1337/goradio/pkg/ffmpeg"
	"github.com/jgilman1337/goradio/pkg/imagemagick"
	"github.com/jgilman1337/goradio/pkg/util/duration"
	"go.yaml.in/yaml/v4"
)

// defaultWH is the fallback artwork width and height in pixels.
const defaultWH = 512

// defaultPlayheadClockRate is the mount publish pacing scale when a stream
// omits playhead_clock_rate.
const defaultPlayheadClockRate = 1.0

// legacyAudioStreamName is the audio_streams map key used when a manifest
// still declares the singular audio_stream block.
const legacyAudioStreamName = "default"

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
	// PlaybackSpeed is the FFmpeg atempo rate for library and filler tracks.
	// Plugin items use the playback_speed dial on the plugin. 1 leaves audio unchanged.
	// Listeners still play the stream at 1x; the encoded audio is already faster.
	PlaybackSpeed float64 `json:"playback_speed,omitempty" yaml:"playback_speed" mapstructure:"-"`
	// Unlisted is true when the station should not be listed in the station list.
	Unlisted bool `json:"unlisted" yaml:"unlisted" mapstructure:"unlisted"`
	// AutoSkipIdle is how long the station must have zero listeners before the
	// next listener starts the following song instead of the paused one.
	// Zero, the default, resumes the paused song. Years and months are rejected;
	// use weeks, days, or hours, as in 1w or 12h.
	AutoSkipIdle time.Duration `json:"auto_skip_idle,omitempty" yaml:"-" mapstructure:"-"`
	// RootDataDir is the root directory for the station's backing audio files.
	// When plugins are enabled this library is filler until a plugin item is ready.
	RootDataDir string `json:"root_data_dir" yaml:"root_data_dir" mapstructure:"root_data_dir" validate:"required"`
	// PluginsDir is the directory of Lua source plugins. Empty disables plugins.
	PluginsDir string `json:"plugins_dir,omitempty" yaml:"plugins_dir" mapstructure:"plugins_dir"`
	// Plugins holds each script's dial values, keyed by the script name without .lua.
	// The map is copied from the raw YAML document so dial scalars are not coerced
	// before the script's own schema checks them.
	Plugins map[string]map[string]any `json:"plugins,omitempty" yaml:"-" mapstructure:"-"`
	// PlayerUi configures the optional station-specific player UI.
	PlayerUi *PlayerUi `json:"player_ui,omitempty" yaml:"player_ui" mapstructure:"player_ui"`
	// Artwork is station cover art and the fallback for songs without embedded art.
	Artwork *Artwork `json:"artwork" yaml:"artwork" mapstructure:"artwork" validate:"required"`
	// AudioStreams is the Icecast-style mounts for this station, keyed by
	// the name clients pass as ?stream= on GET /listen and /playing.
	AudioStreams map[string]*AudioStream `json:"audio_streams" yaml:"audio_streams" mapstructure:"audio_streams"`
	// AudioStream is the default mount after defaults are applied. YAML may
	// still declare this singular block; it is migrated into AudioStreams.
	AudioStream *AudioStream `json:"audio_stream,omitempty" yaml:"audio_stream" mapstructure:"audio_stream"`
	// Queues is the queue information for the station.
	Queues *Queues `json:"queues" yaml:"queues" mapstructure:"queues"`
	// PlayheadClockRate is a YAML-only fallback copied onto mounts that omit
	// their own playhead_clock_rate. Prefer setting the rate per stream.
	PlayheadClockRate float64 `json:"-" yaml:"playhead_clock_rate" mapstructure:"playhead_clock_rate"`
	// streamOrder is audio_streams map keys in YAML document order. When no
	// mount is marked default, the first name here becomes the default.
	streamOrder []string
}

// PlayerUi configures files served for a station-specific player.
type PlayerUi struct {
	// RootDir is the filesystem root containing the player UI files.
	RootDir string `json:"root_dir" yaml:"root_dir" mapstructure:"root_dir" validate:"required"`
	// IndexName is the entrypoint file served at the station player URL.
	IndexName string `json:"index_name" yaml:"index_name" mapstructure:"index_name"`
	// Stylesheet is an optional stylesheet layered over the embedded player.
	Stylesheet string `json:"stylesheet,omitempty" yaml:"stylesheet" mapstructure:"stylesheet"`
	// ShowNav reports whether the site shell shows its navbar on this station's
	// play page. Nil picks a default from the player UI mode. False hides the
	// bar. A visit with ?show_nav=false hides it too.
	ShowNav *bool `json:"show_nav,omitempty" yaml:"show_nav" mapstructure:"show_nav"`
}

// Artwork is the artwork for the station. This struct also controls the songs' artwork.
type Artwork struct {
	// Artwork holds encoded cover bytes, MIME type, and pixel size.
	ffmpeg.Artwork `mapstructure:",squash"`

	// FallbackPath is the path to the fallback artwork.
	// It is YAML-only; listeners get the resolved cover bytes, not a filesystem path.
	FallbackPath string `json:"-" yaml:"fallback_path" mapstructure:"fallback_path"`

	// AlwaysFallback is true when the fallback artwork should be used for all songs.
	AlwaysFallback bool `json:"always_fallback" yaml:"always_fallback" mapstructure:"always_fallback"`
}

// AudioStream is one encoded listener mount. Omitted codec fields default to
// MP3, 192 kbps, and 44100 Hz.
type AudioStream struct {
	// Name is the audio_streams map key and the ?stream= selector. It is
	// filled from YAML keys and is not written back as a nested field.
	Name string `json:"name" yaml:"-" mapstructure:"-"`
	// DisplayName is the listener-facing label for this mount.
	DisplayName string `json:"display_name" yaml:"display_name" mapstructure:"display_name"`
	// Default is true when GET /listen without ?stream= uses this mount.
	Default bool `json:"default,omitempty" yaml:"default" mapstructure:"default"`
	// Format is the listener codec and muxer (AAC, MP3, or OPUS). Empty is MP3.
	Format atypes.Format `json:"format" yaml:"format" mapstructure:"format"`
	// Bitrate is the target encode rate in kilobits per second. Empty is 192.
	Bitrate atypes.Bitrate `json:"bitrate" yaml:"bitrate" mapstructure:"bitrate"`
	// SampleRate is the encode rate in hertz. Empty is 44100. Opus is coerced
	// to 48000 because libopus cannot encode 44100.
	SampleRate atypes.SampleRate `json:"sample_rate" yaml:"sample_rate" mapstructure:"sample_rate"`
	// PlayheadClockRate multiplies this mount's outbound kbps relative to
	// wall time. 1.0 sends the configured bitrate each wall second.
	PlayheadClockRate float64 `json:"playhead_clock_rate" yaml:"playhead_clock_rate" mapstructure:"playhead_clock_rate"`
}

// DefaultAudioStream returns the mount used when ?stream= is omitted.
func (m *Manifest) DefaultAudioStream() *AudioStream {
	if m == nil {
		return nil
	}
	for _, name := range m.orderedStreamNames() {
		if stream := m.AudioStreams[name]; stream != nil && stream.Default {
			return stream
		}
	}
	if m.AudioStream != nil {
		return m.AudioStream
	}
	names := m.orderedStreamNames()
	if len(names) == 0 {
		return nil
	}
	return m.AudioStreams[names[0]]
}

// DefaultStreamName is the audio_streams key used when ?stream= is omitted.
func (m *Manifest) DefaultStreamName() string {
	if stream := m.DefaultAudioStream(); stream != nil {
		return stream.Name
	}
	return ""
}

// AudioStreamNamed returns the mount registered under name.
func (m *Manifest) AudioStreamNamed(name string) (*AudioStream, bool) {
	if m == nil || name == "" || len(m.AudioStreams) == 0 {
		return nil, false
	}
	stream, ok := m.AudioStreams[name]
	return stream, ok && stream != nil
}

// AudioStreamNames returns mount keys with the default mount first, then the
// remaining keys in YAML map order.
func (m *Manifest) AudioStreamNames() []string {
	order := m.orderedStreamNames()
	if len(order) == 0 {
		return nil
	}
	defaultName := m.DefaultStreamName()
	names := make([]string, 0, len(order))
	if defaultName != "" {
		names = append(names, defaultName)
	}
	for _, name := range order {
		if name == defaultName {
			continue
		}
		names = append(names, name)
	}
	return names
}

// orderedStreamNames returns audio_streams keys in YAML order, then any
// leftover keys sorted so a map-only load stays deterministic.
func (m *Manifest) orderedStreamNames() []string {
	if m == nil || len(m.AudioStreams) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(m.AudioStreams))
	names := make([]string, 0, len(m.AudioStreams))
	for _, name := range m.streamOrder {
		if _, ok := m.AudioStreams[name]; !ok {
			continue
		}
		if _, dup := seen[name]; dup {
			continue
		}
		seen[name] = struct{}{}
		names = append(names, name)
	}
	leftover := make([]string, 0)
	for name := range m.AudioStreams {
		if _, ok := seen[name]; ok {
			continue
		}
		leftover = append(leftover, name)
	}
	sort.Strings(leftover)
	return append(names, leftover...)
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
	return loadManifest(data, "", nil)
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

	return loadManifest(structure, filepath.Dir(path), audioStreamsYAMLOrder(data))
}

// loadManifest loads a manifest from a map structure.
func loadManifest(data MapStructure, baseDir string, streamOrder []string) (*Manifest, error) {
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
	manifest.streamOrder = streamOrder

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
	// Plugin scripts live beside the manifest unless the path is already absolute.
	if manifest.PluginsDir != "" &&
		baseDir != "" && !filepath.IsAbs(manifest.PluginsDir) {
		manifest.PluginsDir = filepath.Join(baseDir, manifest.PluginsDir)
	}
	plugins, err := pluginsFromRaw(data["plugins"])
	if err != nil {
		return nil, err
	}
	manifest.Plugins = plugins
	speed, err := parsePlaybackSpeed(data["playback_speed"])
	if err != nil {
		return nil, err
	}
	manifest.PlaybackSpeed = speed
	idle, err := parseAutoSkipIdle(data["auto_skip_idle"])
	if err != nil {
		return nil, err
	}
	manifest.AutoSkipIdle = idle
	if manifest.PlayerUi != nil &&
		manifest.PlayerUi.RootDir != "" &&
		baseDir != "" &&
		!filepath.IsAbs(manifest.PlayerUi.RootDir) {
		manifest.PlayerUi.RootDir = filepath.Join(baseDir, manifest.PlayerUi.RootDir)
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

// parsePlaybackSpeed reads a manifest playback_speed value.
// Empty means 1. A trailing x, as in 1.25x, is optional. The rate must be positive.
func parsePlaybackSpeed(value any) (float64, error) {
	if value == nil {
		return 1, nil
	}
	var parsed float64
	switch item := value.(type) {
	case string:
		text := strings.TrimSpace(strings.ToLower(item))
		text = strings.TrimSuffix(text, "x")
		if text == "" {
			return 1, nil
		}
		number, err := strconv.ParseFloat(text, 64)
		if err != nil || number <= 0 {
			return 0, fmt.Errorf("station: playback_speed must be a positive rate such as 1.25x")
		}
		parsed = number
	case float64:
		parsed = item
	case float32:
		parsed = float64(item)
	case int:
		parsed = float64(item)
	case int64:
		parsed = float64(item)
	case uint64:
		parsed = float64(item)
	default:
		return 0, fmt.Errorf("station: playback_speed must be a positive rate such as 1.25x")
	}
	if parsed <= 0 {
		return 0, fmt.Errorf("station: playback_speed must be a positive rate such as 1.25x")
	}
	return parsed, nil
}

// parseAutoSkipIdle reads a manifest auto_skip_idle value.
// Empty and zero disable the skip. A value such as 12h, 1d, or 1w is how long
// the station must be empty before a returning listener hears the next song.
func parseAutoSkipIdle(value any) (time.Duration, error) {
	// Omitted means resume the paused song.
	if value == nil {
		return 0, nil
	}
	text, ok := value.(string)
	if !ok {
		return 0, fmt.Errorf("station: auto_skip_idle must be a duration such as 12h or 1w")
	}
	text = strings.TrimSpace(text)
	// An explicit zero keeps the paused song.
	if text == "" || text == "0" || text == "0s" {
		return 0, nil
	}
	span, err := duration.Parse(text)
	// Years and months have no single length, so they cannot be an idle timeout.
	if err != nil || span.Years != 0 || span.Months != 0 || span.Fixed <= 0 || !span.Positive() {
		return 0, fmt.Errorf("station: auto_skip_idle must be a duration such as 12h or 1w")
	}
	return span.Fixed, nil
}

// defaultShowNav reports whether the play page should include the site navbar
// when the manifest omits show_nav.
func defaultShowNav(manifest *Manifest) bool {
	if manifest == nil || manifest.PlayerUi == nil {
		return true
	}
	// A CSS theme or custom HTML page is meant to fill the viewport.
	if manifest.PlayerUi.Stylesheet != "" || manifest.PlayerUi.IndexName != "" {
		return false
	}
	return true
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
	if manifest.PlayerUi != nil &&
		manifest.PlayerUi.Stylesheet != "" &&
		manifest.PlayerUi.IndexName != "" {
		return fmt.Errorf("station: player_ui.stylesheet and player_ui.index_name are mutually exclusive")
	}
	if manifest.PlayerUi != nil &&
		manifest.PlayerUi.Stylesheet == "" &&
		manifest.PlayerUi.IndexName == "" {
		manifest.PlayerUi.IndexName = "index.html"
	}
	// Show the site navbar on the builtin play page unless the station ships a
	// full-page player skin or HTML that should own the viewport.
	if manifest.PlayerUi != nil && manifest.PlayerUi.ShowNav == nil {
		shown := defaultShowNav(manifest)
		manifest.PlayerUi.ShowNav = &shown
	}

	// Apply the defaults for the queues.
	if manifest.Queues == nil {
		manifest.Queues = &Queues{}
	}
	if manifest.Queues.PrevQueueSize <= 0 {
		manifest.Queues.PrevQueueSize = 10
	}
	if manifest.Queues.NextQueueSize <= 0 {
		manifest.Queues.NextQueueSize = 10
	}

	if err := normalizeAudioStreams(manifest); err != nil {
		return err
	}

	// Create the fallback artwork configuration when the manifest omits it.
	if manifest.Artwork == nil {
		manifest.Artwork = &Artwork{}
	}

	// Apply the defaults for the artwork.
	// Set the default width and height.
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

		fallbackBytes, err := imagemagick.Convert(
			manifest.Artwork.FallbackPath,
			format,
			manifest.Artwork.Width,
			manifest.Artwork.Height,
		)
		if err != nil {
			return err
		}

		manifest.Artwork.Data = fallbackBytes
		manifest.Artwork.MimeType = format.MimeType()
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

		manifest.Artwork.Data = wordmark
		manifest.Artwork.MimeType = opts.Format.MimeType()
	}

	return nil
}

// normalizeAudioStreams migrates a singular audio_stream block, fills codec
// defaults, and selects exactly one default mount.
func normalizeAudioStreams(manifest *Manifest) error {
	if manifest == nil {
		return fmt.Errorf("station: nil manifest")
	}

	if manifest.PlayheadClockRate < 0 {
		return fmt.Errorf("station: playhead_clock_rate must be positive")
	}

	if len(manifest.AudioStreams) == 0 {
		if manifest.AudioStream == nil {
			return fmt.Errorf("station: audio_streams is required")
		}
		if manifest.AudioStream.Name == "" {
			manifest.AudioStream.Name = legacyAudioStreamName
		}
		manifest.AudioStream.Default = true
		manifest.AudioStreams = map[string]*AudioStream{
			manifest.AudioStream.Name: manifest.AudioStream,
		}
	} else if manifest.AudioStream != nil {
		return fmt.Errorf("station: set audio_streams or audio_stream, not both")
	}

	var defaultNames []string
	for name, stream := range manifest.AudioStreams {
		if name == "" {
			return fmt.Errorf("station: audio stream name must not be empty")
		}
		if stream == nil {
			return fmt.Errorf("station: audio stream %q is empty", name)
		}
		stream.Name = name
		if err := applyAudioStreamDefaults(stream, manifest.PlayheadClockRate); err != nil {
			return fmt.Errorf("station: audio stream %q: %w", name, err)
		}
		if stream.Default {
			defaultNames = append(defaultNames, name)
		}
	}

	names := manifest.orderedStreamNames()
	switch len(defaultNames) {
	case 0:
		if len(names) == 0 {
			return fmt.Errorf("station: audio_streams is required")
		}
		manifest.AudioStreams[names[0]].Default = true
	case 1:
		// One YAML default is the listen URL when ?stream= is omitted.
	default:
		sort.Strings(defaultNames)
		return fmt.Errorf("station: multiple default audio streams: %s", strings.Join(defaultNames, ", "))
	}

	manifest.AudioStream = manifest.DefaultAudioStream()
	return nil
}

// applyAudioStreamDefaults fills omitted codec, label, and clock-rate fields.
func applyAudioStreamDefaults(stream *AudioStream, stationClockRate float64) error {
	if stream == nil {
		return fmt.Errorf("empty stream")
	}
	if stream.Format == "" {
		stream.Format = atypes.DefaultFormat
	}
	if stream.Bitrate == "" {
		stream.Bitrate = atypes.DefaultBitrate
	}
	if stream.SampleRate == "" {
		stream.SampleRate = atypes.DefaultSampleRate
	}
	if stream.DisplayName == "" {
		stream.DisplayName = stream.Name
	}
	if stream.PlayheadClockRate < 0 {
		return fmt.Errorf("playhead_clock_rate must be positive")
	}
	if stream.PlayheadClockRate == 0 {
		if stationClockRate > 0 {
			stream.PlayheadClockRate = stationClockRate
		} else {
			stream.PlayheadClockRate = defaultPlayheadClockRate
		}
	}
	return nil
}

// audioStreamsYAMLOrder returns audio_streams keys in document order.
func audioStreamsYAMLOrder(data []byte) []string {
	var root yaml.Node
	if err := yaml.Unmarshal(data, &root); err != nil {
		return nil
	}
	mapping := yamlMapping(&root)
	if mapping == nil {
		return nil
	}
	streams := yamlMapValue(mapping, "audio_streams")
	if streams == nil || streams.Kind != yaml.MappingNode {
		return nil
	}
	names := make([]string, 0, len(streams.Content)/2)
	for i := 0; i+1 < len(streams.Content); i += 2 {
		name := streams.Content[i].Value
		if name == "" {
			continue
		}
		names = append(names, name)
	}
	return names
}

// yamlMapping returns the root mapping node of a YAML document.
func yamlMapping(node *yaml.Node) *yaml.Node {
	if node == nil {
		return nil
	}
	if node.Kind == yaml.DocumentNode && len(node.Content) > 0 {
		node = node.Content[0]
	}
	if node.Kind != yaml.MappingNode {
		return nil
	}
	return node
}

// pluginsFromRaw copies the YAML plugins map without coercing dial values.
// A missing plugins key is an empty configuration, not an error.
func pluginsFromRaw(raw any) (map[string]map[string]any, error) {
	if raw == nil {
		return nil, nil
	}
	groups, ok := stringKeyMap(raw)
	if !ok {
		return nil, fmt.Errorf("station: plugins must be a map of script names")
	}
	plugins := make(map[string]map[string]any, len(groups))
	for name, value := range groups {
		// Each script's dials are one nested map.
		dials, ok := stringKeyMap(value)
		if !ok {
			return nil, fmt.Errorf("station: plugin %q dials must be a map", name)
		}
		copied := make(map[string]any, len(dials))
		for key, dial := range dials {
			copied[key] = dial
		}
		plugins[name] = copied
	}
	return plugins, nil
}

// stringKeyMap accepts the map shapes YAML and mapstructure produce.
func stringKeyMap(raw any) (map[string]any, bool) {
	switch value := raw.(type) {
	case map[string]any:
		return value, true
	case MapStructure:
		return map[string]any(value), true
	case map[any]any:
		out := make(map[string]any, len(value))
		for key, item := range value {
			text, ok := key.(string)
			if !ok {
				return nil, false
			}
			out[text] = item
		}
		return out, true
	default:
		return nil, false
	}
}

// yamlMapValue returns the value node for key in a YAML mapping.
func yamlMapValue(mapping *yaml.Node, key string) *yaml.Node {
	if mapping == nil {
		return nil
	}
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		if mapping.Content[i].Value == key {
			return mapping.Content[i+1]
		}
	}
	return nil
}
