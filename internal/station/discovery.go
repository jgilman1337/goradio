package station

// DiscoverStations builds up a registry of stations from the given root
// directory, storing them in the process-wide station store. It walks the tree
// recursively, so each station may live in its own subdirectory. A symlinked
// stations root is followed, as is a directory symlink that points at a station
// folder outside the root. Only files whose names end in goradio.yml or
// goradio.yaml are treated as manifests; root_data_dir, artwork, and player_ui
// paths in a manifest are resolved relative to that file's directory.
//
// The first manifest that cannot be read or validated aborts discovery.
// Manifests found by an earlier successful discovery stay registered so a
// later ReconcileStations or WatchStations can reload and remove them.
func DiscoverStations(rootDir string) error {
	return syncStations(rootDir, true)
}
