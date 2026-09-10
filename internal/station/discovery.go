package station

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/jgilman1337/goradio/internal/logger"
)

// DiscoverStations builds up a registry of stations from the given root
// directory, storing them in the process-wide station store. Only files whose
// names end in goradio.yml or goradio.yaml are treated as station manifests.
func DiscoverStations(rootDir string) error {
	// Get the process-wide station store. A new store is created if one does not exist.
	store := NewStore()

	// Walk the root directory and discover all the stations.
	return filepath.Walk(rootDir, func(path string, info os.FileInfo, err error) error {
		// If there is an error, return it.
		if err != nil {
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

		// Build the station and add it to the store.
		// The singleton logger is attached to the station for logging.
		logger := logger.Get()
		station := NewStationBuilderFromManifest(manifest).WithLogger(logger).Build()
		station.Start()
		if !store.Add(station) {
			return fmt.Errorf("station: duplicate station ID %q from %q", station.ID, path)
		}
		return nil
	})
}
