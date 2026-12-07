package station_test

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/jgilman1337/goradio/internal/station"
	"github.com/jgilman1337/goradio/pkg/atypes"
)

// TestLoadManifestAppliesDefaults fills display name, genre, stream, and artwork size.
func TestLoadManifestAppliesDefaults(t *testing.T) {
	manifest, err := station.LoadManifestFromYaml(testDataPath(t, "manifest_defaults.yaml"))
	if err != nil {
		t.Fatalf("load manifest: %v", err)
	}

	if manifest.ID != "defaults-station" {
		t.Errorf("id = %q, want defaults-station", manifest.ID)
	}
	if manifest.DisplayName != manifest.ID {
		t.Errorf("display name = %q, want %q", manifest.DisplayName, manifest.ID)
	}
	if manifest.Description == "" {
		t.Error("description should have a default")
	}
	if manifest.Genre == "" {
		t.Error("genre should have a default")
	}
	if manifest.AudioStream.Format != atypes.FormatMP3 {
		t.Errorf("audio format = %q, want MP3", manifest.AudioStream.Format)
	}
	if manifest.AudioStream.Bitrate != atypes.Bitrate192 {
		t.Errorf("audio bitrate = %q, want 192", manifest.AudioStream.Bitrate)
	}
	if manifest.AudioStream.SampleRate != atypes.SampleRate44100 {
		t.Errorf("sample rate = %q, want 44100", manifest.AudioStream.SampleRate)
	}
	if manifest.AudioStream.PlayheadClockRate != 1.0 {
		t.Errorf("playhead_clock_rate = %v, want 1.0", manifest.AudioStream.PlayheadClockRate)
	}
	if !manifest.AudioStream.Default {
		t.Error("legacy audio_stream should become the default mount")
	}
	if _, ok := manifest.AudioStreams["default"]; !ok {
		t.Error("legacy audio_stream should be stored as audio_streams[default]")
	}
	if manifest.Artwork.Width != 512 || manifest.Artwork.Height != 512 {
		t.Errorf("artwork dimensions = %dx%d, want 512x512",
			manifest.Artwork.Width, manifest.Artwork.Height)
	}
	if manifest.PlayerUi != nil {
		t.Error("player_ui should be nil when omitted from YAML")
	}
}

// TestLoadManifestRejectsPlayerHTMLAndStylesheet verifies player UI modes are
// mutually exclusive.
func TestLoadManifestRejectsPlayerHTMLAndStylesheet(t *testing.T) {
	_, err := station.LoadManifest(station.MapStructure{
		"id":            "invalid-player-ui",
		"root_data_dir": "/var/lib/goradio/invalid-player-ui",
		"artwork":       map[string]any{},
		"audio_stream": map[string]any{
			"format": "MP3",
		},
		"player_ui": map[string]any{
			"root_dir":   "/var/lib/goradio/invalid-player-ui",
			"index_name": "index.html",
			"stylesheet": "theme.css",
		},
	})
	if err == nil {
		t.Fatal("expected player HTML and stylesheet conflict")
	}
	if !strings.Contains(err.Error(), "mutually exclusive") {
		t.Fatalf("error = %q, want mutually exclusive error", err)
	}
}

// TestLoadManifestShowNavFalseForPlayerStylesheet hides the bar for CSS-only player themes.
func TestLoadManifestShowNavFalseForPlayerStylesheet(t *testing.T) {
	manifest, err := station.LoadManifest(station.MapStructure{
		"id":            "themed",
		"root_data_dir": "/var/lib/goradio/themed",
		"artwork":       map[string]any{},
		"audio_stream": map[string]any{
			"format": "MP3",
		},
		"player_ui": map[string]any{
			"root_dir":   "/var/lib/goradio/themed/site",
			"stylesheet": "theme.css",
		},
	})
	if err != nil {
		t.Fatalf("load manifest: %v", err)
	}
	if manifest.PlayerUi == nil || manifest.PlayerUi.ShowNav == nil || *manifest.PlayerUi.ShowNav {
		t.Fatal("player_ui.show_nav = true, want false for player_ui.stylesheet")
	}
}

// TestLoadManifestShowNavFalse keeps an explicit hide of the play page navbar.
func TestLoadManifestShowNavFalse(t *testing.T) {
	manifest, err := station.LoadManifest(station.MapStructure{
		"id":            "hidden-nav",
		"root_data_dir": "/var/lib/goradio/hidden-nav",
		"artwork":       map[string]any{},
		"audio_stream": map[string]any{
			"format": "MP3",
		},
		"player_ui": map[string]any{
			"root_dir":   "/var/lib/goradio/hidden-nav/site",
			"index_name": "index.html",
			"show_nav":   false,
		},
	})
	if err != nil {
		t.Fatalf("load manifest: %v", err)
	}
	if manifest.PlayerUi == nil || manifest.PlayerUi.ShowNav == nil || *manifest.PlayerUi.ShowNav {
		t.Fatal("player_ui.show_nav = true, want false")
	}
}

// TestLoadManifestAudioStreamsSelectsDefaultAndFillsClockRates loads Icecast-style mounts.
func TestLoadManifestAudioStreamsSelectsDefaultAndFillsClockRates(t *testing.T) {
	manifest, err := station.LoadManifest(station.MapStructure{
		"id":            "multi",
		"root_data_dir": "/var/lib/goradio/multi",
		"artwork":       map[string]any{},
		"audio_streams": map[string]any{
			"opus_192": map[string]any{
				"display_name":        "OPUS 192kbps",
				"default":             true,
				"format":              "OPUS",
				"bitrate":             "192",
				"sample_rate":         "48000",
				"playhead_clock_rate": 1.025,
			},
			"aac_192": map[string]any{
				"display_name": "AAC 192kbps",
				"format":       "AAC",
				"bitrate":      "192",
				"sample_rate":  "44100",
			},
		},
	})
	if err != nil {
		t.Fatalf("load manifest: %v", err)
	}
	if manifest.AudioStream.Name != "opus_192" || !manifest.AudioStream.Default {
		t.Fatalf("default stream = %+v, want opus_192", manifest.AudioStream)
	}
	if manifest.AudioStream.PlayheadClockRate != 1.025 {
		t.Fatalf("opus clock = %v, want 1.025", manifest.AudioStream.PlayheadClockRate)
	}
	aac, ok := manifest.AudioStreamNamed("aac_192")
	if !ok {
		t.Fatal("missing aac_192")
	}
	if aac.Format != atypes.FormatAAC {
		t.Fatalf("aac format = %q, want AAC", aac.Format)
	}
	if aac.PlayheadClockRate != 1.0 {
		t.Fatalf("aac clock = %v, want 1.0", aac.PlayheadClockRate)
	}
	names := manifest.AudioStreamNames()
	if len(names) != 2 || names[0] != "opus_192" {
		t.Fatalf("names = %v, want opus_192 first", names)
	}
}

// TestLoadManifestFirstYAMLStreamIsDefaultWhenUnmarked uses YAML map order,
// not alphabetical keys, when no mount sets default: true.
func TestLoadManifestFirstYAMLStreamIsDefaultWhenUnmarked(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "station.yaml")
	yamlBody := []byte(`id: first-stream
root_data_dir: .
artwork: {}
audio_streams:
  opus_192:
    format: OPUS
    bitrate: "192"
    sample_rate: "48000"
  aac_192:
    format: AAC
    bitrate: "192"
    sample_rate: "44100"
`)
	if err := os.WriteFile(path, yamlBody, 0o600); err != nil {
		t.Fatalf("write manifest: %v", err)
	}
	manifest, err := station.LoadManifestFromYaml(path)
	if err != nil {
		t.Fatalf("load manifest: %v", err)
	}
	if got := manifest.DefaultStreamName(); got != "opus_192" {
		t.Fatalf("default stream = %q, want opus_192 (first YAML key, not aac_192)", got)
	}
	if !manifest.AudioStreams["opus_192"].Default {
		t.Fatal("first YAML stream should be marked default")
	}
	if manifest.AudioStreams["aac_192"].Default {
		t.Fatal("later YAML stream should not be default")
	}
}

// TestLoadManifestWithFallbackArtwork converts a YAML fallback image to station artwork.
func TestLoadManifestWithFallbackArtwork(t *testing.T) {
	fixture, err := os.ReadFile(testDataPath(t, "manifest_with_fallback.yaml"))
	if err != nil {
		t.Fatalf("read fallback manifest fixture: %v", err)
	}

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "fallback.jpg"), []byte(`P3
2 2
255
38 70 83
42 157 143
42 157 143
38 70 83
`), 0o600); err != nil {
		t.Fatalf("write fallback artwork: %v", err)
	}
	manifestPath := filepath.Join(dir, "manifest.yaml")
	fixture = []byte(strings.ReplaceAll(string(fixture), "/var/lib/goradio/fallback", dir))
	if err := os.WriteFile(manifestPath, fixture, 0o600); err != nil {
		t.Fatalf("write fallback manifest: %v", err)
	}

	manifest, err := station.LoadManifestFromYaml(manifestPath)
	if err != nil {
		t.Fatalf("load manifest with fallback artwork: %v", err)
	}

	if manifest.DisplayName != "Fallback Station" {
		t.Errorf("display name = %q, want Fallback Station", manifest.DisplayName)
	}
	if manifest.Artwork.Width != 320 || manifest.Artwork.Height != 180 {
		t.Errorf("artwork dimensions = %dx%d, want 320x180",
			manifest.Artwork.Width, manifest.Artwork.Height)
	}
}

// TestLoadManifestRequiresRequiredFields rejects YAML missing required keys.
func TestLoadManifestRequiresRequiredFields(t *testing.T) {
	if _, err := station.LoadManifestFromYaml(testDataPath(t, "manifest_invalid.yaml")); err == nil {
		t.Fatal("expected missing required fields to return an error")
	}
}

// TestLoadManifestRejectsBothAudioStreamKeys requires a single schema.
func TestLoadManifestRejectsBothAudioStreamKeys(t *testing.T) {
	_, err := station.LoadManifest(station.MapStructure{
		"id":            "both",
		"root_data_dir": "/var/lib/goradio/both",
		"artwork":       map[string]any{},
		"audio_stream":  map[string]any{"format": "MP3"},
		"audio_streams": map[string]any{
			"mp3_192": map[string]any{"format": "MP3", "default": true},
		},
	})
	if err == nil {
		t.Fatal("expected both audio_stream and audio_streams to fail")
	}
}

// TestLoadManifestParsesPlaybackSpeed accepts 1.25x and a bare number.
func TestLoadManifestParsesPlaybackSpeed(t *testing.T) {
	base := station.MapStructure{
		"id":            "tempo",
		"root_data_dir": "/tmp/songs",
		"artwork":       map[string]any{},
		"audio_stream":  map[string]any{},
	}
	base["playback_speed"] = "1.25x"
	withSuffix, err := station.LoadManifest(base)
	if err != nil {
		t.Fatalf("1.25x: %v", err)
	}
	if withSuffix.PlaybackSpeed != 1.25 {
		t.Fatalf("speed = %v, want 1.25", withSuffix.PlaybackSpeed)
	}
	base["playback_speed"] = 1.5
	withNumber, err := station.LoadManifest(base)
	if err != nil {
		t.Fatalf("1.5: %v", err)
	}
	if withNumber.PlaybackSpeed != 1.5 {
		t.Fatalf("speed = %v, want 1.5", withNumber.PlaybackSpeed)
	}
	base["playback_speed"] = "fast"
	if _, err := station.LoadManifest(base); err == nil {
		t.Fatal("expected an invalid playback_speed to fail")
	}
}

// TestLoadManifestKeepsPluginDials resolves plugins_dir and keeps dial values
// as they appeared in YAML.
func TestLoadManifestKeepsPluginDials(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "station.goradio.yml")
	body := []byte(`id: plugins
display_name: Plugins
root_data_dir: .
artwork: {}
audio_streams:
  mp3_192:
    format: MP3
    default: true
plugins_dir: ./plugins
plugins:
  youtube_rebroadcast:
    channel_ids:
      - UCone
      - UCtwo
    sponsorblock: true
    ready_queue_size: 2
`)
	if err := os.WriteFile(path, body, 0o600); err != nil {
		t.Fatalf("write manifest: %v", err)
	}
	manifest, err := station.LoadManifestFromYaml(path)
	if err != nil {
		t.Fatalf("load manifest: %v", err)
	}
	if manifest.PluginsDir != filepath.Join(dir, "plugins") {
		t.Fatalf("plugins_dir = %q", manifest.PluginsDir)
	}
	dials := manifest.Plugins["youtube_rebroadcast"]
	ids, ok := dials["channel_ids"].([]any)
	if !ok || len(ids) != 2 || ids[0] != "UCone" || ids[1] != "UCtwo" {
		t.Fatalf("channel_ids = %#v", dials["channel_ids"])
	}
	if dials["sponsorblock"] != true {
		t.Fatalf("sponsorblock = %#v", dials["sponsorblock"])
	}
	switch dials["ready_queue_size"].(type) {
	case int, int64, uint64:
	default:
		t.Fatalf("ready_queue_size = %#v, want a whole number", dials["ready_queue_size"])
	}
}

// TestLoadManifestAutoSkipIdleParsesDurations accepts an opt-in idle skip and
// rejects calendar units that do not have a fixed length.
func TestLoadManifestAutoSkipIdleParsesDurations(t *testing.T) {
	manifest, err := station.LoadManifest(station.MapStructure{
		"id":             "idle-skip",
		"root_data_dir":  "/var/lib/goradio/idle-skip",
		"artwork":        map[string]any{},
		"audio_stream":   map[string]any{},
		"auto_skip_idle": "1w12h",
	})
	if err != nil {
		t.Fatalf("load manifest: %v", err)
	}
	if manifest.AutoSkipIdle != 7*24*time.Hour+12*time.Hour {
		t.Fatalf("auto_skip_idle = %s", manifest.AutoSkipIdle)
	}

	omitted, err := station.LoadManifest(station.MapStructure{
		"id":            "no-idle-skip",
		"root_data_dir": "/var/lib/goradio/no-idle-skip",
		"artwork":       map[string]any{},
		"audio_stream":  map[string]any{},
	})
	if err != nil {
		t.Fatalf("load manifest: %v", err)
	}
	if omitted.AutoSkipIdle != 0 {
		t.Fatalf("auto_skip_idle = %s, want 0", omitted.AutoSkipIdle)
	}

	_, err = station.LoadManifest(station.MapStructure{
		"id":             "bad-idle-skip",
		"root_data_dir":  "/var/lib/goradio/bad-idle-skip",
		"artwork":        map[string]any{},
		"audio_stream":   map[string]any{},
		"auto_skip_idle": "1y",
	})
	if err == nil || !strings.Contains(err.Error(), "auto_skip_idle") {
		t.Fatalf("error = %v, want an auto_skip_idle error", err)
	}
}

// testDataPath returns a file under test/test_data relative to this test package.
func testDataPath(t *testing.T, name string) string {
	t.Helper()

	_, testFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("could not locate the test file")
	}
	return filepath.Join(filepath.Dir(testFile), "..", "test_data", name)
}
