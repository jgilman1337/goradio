package station

import (
	"context"
	"time"

	"github.com/jgilman1337/goradio/internal/logger"
)

// ManifestWatchInterval is how often the running server re-reads station manifests.
// The scan polls the tree so edits are noticed on Docker bind mounts, where
// filesystem event notifications are not delivered into the container.
const ManifestWatchInterval = time.Second

// ReconcileStations matches the station store to manifest files under rootDir.
// New manifests are started, deleted manifests are stopped, and a changed
// manifest restarts that station. An invalid file is logged once. When that
// path already had a running station, the previous station keeps broadcasting.
// The failed file is not loaded again until its own bytes change. A file the
// manifest names appearing later, such as fallback artwork, does not cause
// another attempt.
func ReconcileStations(rootDir string) {
	// A scan error was already logged. The server stays up either way.
	_ = syncStations(rootDir, false)
}

// WatchStations rescans rootDir until ctx is canceled. interval is how long
// to wait between scans. A non-positive interval uses ManifestWatchInterval.
func WatchStations(ctx context.Context, rootDir string, interval time.Duration) {
	// Callers that pass zero get the same cadence as the server process.
	if interval <= 0 {
		interval = ManifestWatchInterval
	}
	log := logger.Get()
	log.Info("watching station manifests", "root", rootDir, "interval", interval.String())

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		// Shutdown can win the race before the next scan starts.
		if ctx.Err() != nil {
			return
		}
		ReconcileStations(rootDir)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
