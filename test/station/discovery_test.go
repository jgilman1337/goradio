package station_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/jgilman1337/goradio/internal/station"
)

// TestDiscoverStationsLoadsManifests registers a YAML station and resolves RootDataDir.
func TestDiscoverStationsLoadsManifests(t *testing.T) {
	root := t.TempDir()
	stationDir := filepath.Join(root, "alpha")
	if err := os.Mkdir(stationDir, 0o755); err != nil {
		t.Fatalf("create station directory: %v", err)
	}
	songsDir := filepath.Join(stationDir, "rock_songs")
	if err := os.Mkdir(songsDir, 0o755); err != nil {
		t.Fatalf("create songs directory: %v", err)
	}

	manifestPath := filepath.Join(stationDir, "rock.goradio.yaml")
	manifest := []byte(`id: discovery-station
root_data_dir: rock_songs
artwork: {}
audio_stream: {}
`)
	if err := os.WriteFile(manifestPath, manifest, 0o600); err != nil {
		t.Fatalf("write manifest: %v", err)
	}
	if err := os.WriteFile(filepath.Join(stationDir, "project.yml"), []byte("not: a station"), 0o600); err != nil {
		t.Fatalf("write unrelated YAML: %v", err)
	}

	if err := station.DiscoverStations(root); err != nil {
		t.Fatalf("discover stations: %v", err)
	}

	loaded, ok := station.NewStore().Get("discovery-station")
	if !ok {
		t.Fatal("discovered station was not registered")
	}
	t.Cleanup(loaded.Stop)
	if loaded.Manifest == nil {
		t.Fatal("discovered station has no manifest")
	}
	if loaded.Manifest.ID != "discovery-station" {
		t.Fatalf("manifest ID = %q, want discovery-station", loaded.Manifest.ID)
	}
	if loaded.Manifest.RootDataDir != songsDir {
		t.Fatalf("root data directory = %q, want %q", loaded.Manifest.RootDataDir, songsDir)
	}
}

// TestDiscoverStationsSkipsDuplicateIDs keeps the first manifest and ignores later copies.
func TestDiscoverStationsSkipsDuplicateIDs(t *testing.T) {
	root := t.TempDir()
	manifest := []byte(`id: duplicate-station
root_data_dir: .
artwork: {}
audio_stream: {}
`)
	for _, name := range []string{"one", "two"} {
		dir := filepath.Join(root, name)
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatalf("create station directory: %v", err)
		}
		if err := os.WriteFile(filepath.Join(dir, "manifest.goradio.yml"), manifest, 0o600); err != nil {
			t.Fatalf("write manifest: %v", err)
		}
	}

	if err := station.DiscoverStations(root); err != nil {
		t.Fatalf("discover stations: %v", err)
	}
	loaded, ok := station.NewStore().Get("duplicate-station")
	if !ok {
		t.Fatal("first station was not registered")
	}
	t.Cleanup(loaded.Stop)
}
