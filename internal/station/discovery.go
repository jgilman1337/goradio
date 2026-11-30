package station

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/jgilman1337/goradio/internal/logger"
	"github.com/jgilman1337/goradio/internal/plugin"
)

// DiscoverStations builds up a registry of stations from the given root
// directory, storing them in the process-wide station store. It walks the tree
// recursively, so each station may live in its own subdirectory. Only files
// whose names end in goradio.yml or goradio.yaml are treated as manifests;
// root_data_dir, artwork, and player_ui paths in a manifest are resolved
// relative to that file's directory.
func DiscoverStations(rootDir string) error {
	// Get the process-wide station store. A new store is created if one does not exist.
	store := NewStore()
	log := logger.Get()

	// Walk the root directory and discover all the stations.
	return filepath.Walk(rootDir, func(path string, info os.FileInfo, err error) error {
		// A mode-600 album inside a station data dir must not abort discovery
		// or Docker will restart the process in a tight loop.
		if err != nil {
			if os.IsPermission(err) {
				if info != nil && info.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			return err
		}

		// If the path is a directory, skip it.
		if info == nil || info.IsDir() {
			return nil
		}

		// If the path is not a goradio manifest, skip it. The station root may
		// contain unrelated YAML files, such as vendored project metadata.
		name := strings.ToLower(filepath.Base(path))
		if !strings.HasSuffix(name, "goradio.yaml") &&
			!strings.HasSuffix(name, "goradio.yml") {
			return nil
		}

		// Load the manifest.
		manifest, err := LoadManifestFromYaml(path)
		if err != nil {
			return fmt.Errorf("station: load manifest %q: %w", path, err)
		}

		// A bad plugin dial aborts discovery the same way a bad manifest does,
		// so the process does not broadcast a station whose script cannot run.
		if err := plugin.Validate(manifest.PluginsDir, manifest.Plugins); err != nil {
			return fmt.Errorf("station: plugins for %q: %w", manifest.ID, err)
		}

		// Build the station and add it to the store before Start so a
		// duplicate ID cannot launch a second pair of queue workers.
		station := NewStationBuilderFromManifest(manifest).WithLogger(log).Build()
		if !store.Add(station) {
			log.Warn("skipping duplicate station ID", "id", station.ID, "path", path)
			return nil
		}
		station.Start()
		return nil
	})
}
