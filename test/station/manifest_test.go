package station_test

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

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
	if manifest.AudioStream.Format != atypes.DefaultFormat {
		t.Errorf("audio format = %q, want %q", manifest.AudioStream.Format, atypes.DefaultFormat)
	}
	if manifest.AudioStream.Bitrate != atypes.DefaultBitrate {
		t.Errorf("audio bitrate = %q, want %q", manifest.AudioStream.Bitrate, atypes.DefaultBitrate)
	}
	if manifest.AudioStream.SampleRate != atypes.DefaultSampleRate {
		t.Errorf("sample rate = %q, want %q", manifest.AudioStream.SampleRate, atypes.DefaultSampleRate)
	}
	if manifest.Artwork.Width != 512 || manifest.Artwork.Height != 512 {
		t.Errorf("artwork dimensions = %dx%d, want 512x512",
			manifest.Artwork.Width, manifest.Artwork.Height)
	}
	if manifest.PlayheadClockRate != 1.0 {
		t.Errorf("playhead_clock_rate = %v, want 1.0", manifest.PlayheadClockRate)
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

// testDataPath returns a file under test/test_data relative to this test package.
func testDataPath(t *testing.T, name string) string {
	t.Helper()

	_, testFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("could not locate the test file")
	}
	return filepath.Join(filepath.Dir(testFile), "..", "test_data", name)
}
