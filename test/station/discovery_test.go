package station_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jgilman1337/goradio/internal/station"
	"github.com/jgilman1337/goradio/pkg/atypes"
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

// manifestYAML is a station manifest with the given id and display name.
func manifestYAML(id, displayName string) []byte {
	return []byte("id: " + id + "\n" +
		"display_name: " + displayName + "\n" +
		"root_data_dir: .\n" +
		"artwork: {}\n" +
		"audio_stream: {}\n")
}

// writeManifest creates dir and writes name inside it.
func writeManifest(t *testing.T, dir, name, id, displayName string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("create station directory: %v", err)
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, manifestYAML(id, displayName), 0o600); err != nil {
		t.Fatalf("write manifest: %v", err)
	}
	return path
}

// stopStation removes id from the store and stops its workers when the test ends.
func stopStation(t *testing.T, id string) {
	t.Helper()
	t.Cleanup(func() {
		loaded, ok := station.NewStore().Get(id)
		if !ok {
			return
		}
		station.NewStore().Remove(id)
		loaded.Stop()
	})
}

// TestDiscoverStationsRejectsInvalidManifest fails startup when a manifest cannot be parsed.
func TestDiscoverStationsRejectsInvalidManifest(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "bad.goradio.yml"), []byte("id: [\n"), 0o600); err != nil {
		t.Fatalf("write manifest: %v", err)
	}
	if err := station.DiscoverStations(root); err == nil {
		t.Fatal("invalid manifest was accepted")
	}
}

// TestReconcileStationsTracksManifestFiles adds, reloads, and removes stations as files change.
func TestReconcileStationsTracksManifestFiles(t *testing.T) {
	root := t.TempDir()
	alphaDir := filepath.Join(root, "alpha")
	writeManifest(t, alphaDir, "alpha.goradio.yml", "reconcile-alpha", "Alpha")
	if err := station.DiscoverStations(root); err != nil {
		t.Fatalf("discover stations: %v", err)
	}
	stopStation(t, "reconcile-alpha")

	first, ok := station.NewStore().Get("reconcile-alpha")
	if !ok {
		t.Fatal("alpha was not registered")
	}
	if first.Manifest.DisplayName != "Alpha" {
		t.Fatalf("display name = %q, want Alpha", first.Manifest.DisplayName)
	}

	// An unchanged tree must not rebuild the running station.
	station.ReconcileStations(root)
	if got, ok := station.NewStore().Get("reconcile-alpha"); !ok || got != first {
		t.Fatal("unchanged manifest replaced the running station")
	}

	writeManifest(t, alphaDir, "alpha.goradio.yml", "reconcile-alpha", "Alpha Edited")
	station.ReconcileStations(root)
	edited, ok := station.NewStore().Get("reconcile-alpha")
	if !ok {
		t.Fatal("edited station was not registered")
	}
	if edited == first {
		t.Fatal("edited manifest kept the previous station")
	}
	if edited.Manifest.DisplayName != "Alpha Edited" {
		t.Fatalf("display name = %q, want Alpha Edited", edited.Manifest.DisplayName)
	}

	// A broken save keeps the station that was already on air.
	if err := os.WriteFile(filepath.Join(alphaDir, "alpha.goradio.yml"), []byte("id: [\n"), 0o600); err != nil {
		t.Fatalf("write invalid manifest: %v", err)
	}
	station.ReconcileStations(root)
	if got, ok := station.NewStore().Get("reconcile-alpha"); !ok || got != edited {
		t.Fatal("invalid manifest replaced the running station")
	}
	station.ReconcileStations(root)
	if got, ok := station.NewStore().Get("reconcile-alpha"); !ok || got != edited {
		t.Fatal("repeated invalid manifest replaced the running station")
	}

	betaDir := filepath.Join(root, "beta")
	writeManifest(t, betaDir, "beta.goradio.yml", "reconcile-beta", "Beta")
	station.ReconcileStations(root)
	stopStation(t, "reconcile-beta")
	if _, ok := station.NewStore().Get("reconcile-beta"); !ok {
		t.Fatal("new manifest was not registered")
	}

	if err := os.Remove(filepath.Join(alphaDir, "alpha.goradio.yml")); err != nil {
		t.Fatalf("remove manifest: %v", err)
	}
	station.ReconcileStations(root)
	if _, ok := station.NewStore().Get("reconcile-alpha"); ok {
		t.Fatal("deleted manifest stayed registered")
	}
	if _, ok := station.NewStore().Get("reconcile-beta"); !ok {
		t.Fatal("unrelated station was removed")
	}
}

// TestReconcileStationsPromotesDuplicateWhenWinnerIsDeleted starts the skipped copy.
func TestReconcileStationsPromotesDuplicateWhenWinnerIsDeleted(t *testing.T) {
	root := t.TempDir()
	writeManifest(t, filepath.Join(root, "one"), "station.goradio.yml", "reconcile-dup", "One")
	writeManifest(t, filepath.Join(root, "two"), "station.goradio.yml", "reconcile-dup", "Two")
	if err := station.DiscoverStations(root); err != nil {
		t.Fatalf("discover stations: %v", err)
	}
	stopStation(t, "reconcile-dup")

	winner, ok := station.NewStore().Get("reconcile-dup")
	if !ok {
		t.Fatal("duplicate station was not registered")
	}
	if winner.Manifest.DisplayName != "One" {
		t.Fatalf("display name = %q, want One", winner.Manifest.DisplayName)
	}

	if err := os.Remove(filepath.Join(root, "one", "station.goradio.yml")); err != nil {
		t.Fatalf("remove winning manifest: %v", err)
	}
	station.ReconcileStations(root)
	promoted, ok := station.NewStore().Get("reconcile-dup")
	if !ok {
		t.Fatal("remaining manifest was not registered")
	}
	if promoted == winner {
		t.Fatal("deleted manifest left the original station running")
	}
	if promoted.Manifest.DisplayName != "Two" {
		t.Fatalf("display name = %q, want Two", promoted.Manifest.DisplayName)
	}
}

// TestWatchStationsLoadsNewManifest picks up a file created after the watch starts.
func TestWatchStationsLoadsNewManifest(t *testing.T) {
	root := t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		station.WatchStations(ctx, root, 20*time.Millisecond)
	}()

	writeManifest(t, filepath.Join(root, "live"), "live.goradio.yml", "reconcile-watch", "Live")
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Error("watch did not stop")
		}
		loaded, ok := station.NewStore().Get("reconcile-watch")
		if !ok {
			return
		}
		station.NewStore().Remove("reconcile-watch")
		loaded.Stop()
	})

	deadline := time.Now().Add(2 * time.Second)
	for {
		if _, ok := station.NewStore().Get("reconcile-watch"); ok {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("watch did not load the new manifest")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// TestWatchStationsStopsWhenCanceled returns without waiting out the interval.
func TestWatchStationsStopsWhenCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	done := make(chan struct{})
	go func() {
		defer close(done)
		station.WatchStations(ctx, t.TempDir(), 0)
	}()
	select {
	case <-done:
	case <-time.After(200 * time.Millisecond):
		t.Fatal("canceled watch did not return")
	}
}

// TestReconcileStationsRenamesID drops the old id and starts the new one.
func TestReconcileStationsRenamesID(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "alpha")
	path := writeManifest(t, dir, "alpha.goradio.yml", "reconcile-old-id", "Before")
	if err := station.DiscoverStations(root); err != nil {
		t.Fatalf("discover stations: %v", err)
	}
	stopStation(t, "reconcile-old-id")
	stopStation(t, "reconcile-new-id")

	if err := os.WriteFile(path, manifestYAML("reconcile-new-id", "After"), 0o600); err != nil {
		t.Fatalf("rewrite manifest: %v", err)
	}
	station.ReconcileStations(root)
	if _, ok := station.NewStore().Get("reconcile-old-id"); ok {
		t.Fatal("old station id stayed registered")
	}
	renamed, ok := station.NewStore().Get("reconcile-new-id")
	if !ok {
		t.Fatal("renamed station was not registered")
	}
	if renamed.Manifest.DisplayName != "After" {
		t.Fatalf("display name = %q, want After", renamed.Manifest.DisplayName)
	}
}

// TestReconcileStationsKeepsIDWhenRenameCollides leaves both stations running.
func TestReconcileStationsKeepsIDWhenRenameCollides(t *testing.T) {
	root := t.TempDir()
	writeManifest(t, filepath.Join(root, "alpha"), "alpha.goradio.yml", "reconcile-keep", "Keep")
	beta := writeManifest(t, filepath.Join(root, "beta"), "beta.goradio.yml", "reconcile-move", "Move")
	if err := station.DiscoverStations(root); err != nil {
		t.Fatalf("discover stations: %v", err)
	}
	stopStation(t, "reconcile-keep")
	stopStation(t, "reconcile-move")

	kept, ok := station.NewStore().Get("reconcile-keep")
	if !ok {
		t.Fatal("kept station was not registered")
	}
	moved, ok := station.NewStore().Get("reconcile-move")
	if !ok {
		t.Fatal("moving station was not registered")
	}

	if err := os.WriteFile(beta, manifestYAML("reconcile-keep", "Stolen"), 0o600); err != nil {
		t.Fatalf("rewrite manifest: %v", err)
	}
	station.ReconcileStations(root)
	station.ReconcileStations(root)
	if got, ok := station.NewStore().Get("reconcile-keep"); !ok || got != kept {
		t.Fatal("id collision replaced the station that already owned the id")
	}
	if got, ok := station.NewStore().Get("reconcile-move"); !ok || got != moved {
		t.Fatal("id collision stopped the station whose file changed")
	}
}

// TestReconcileStationsRestoresPreviousManifest keeps the running station when
// a bad save is replaced by the same bytes that were already on air.
func TestReconcileStationsRestoresPreviousManifest(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "alpha")
	path := writeManifest(t, dir, "alpha.goradio.yml", "reconcile-restore", "Same")
	if err := station.DiscoverStations(root); err != nil {
		t.Fatalf("discover stations: %v", err)
	}
	stopStation(t, "reconcile-restore")
	running, ok := station.NewStore().Get("reconcile-restore")
	if !ok {
		t.Fatal("station was not registered")
	}

	if err := os.WriteFile(path, []byte("id: [\n"), 0o600); err != nil {
		t.Fatalf("write invalid manifest: %v", err)
	}
	station.ReconcileStations(root)
	if err := os.WriteFile(path, manifestYAML("reconcile-restore", "Same"), 0o600); err != nil {
		t.Fatalf("restore manifest: %v", err)
	}
	station.ReconcileStations(root)
	if got, ok := station.NewStore().Get("reconcile-restore"); !ok || got != running {
		t.Fatal("restored manifest restarted the station")
	}

	if err := os.WriteFile(path, manifestYAML("reconcile-restore", "Changed"), 0o600); err != nil {
		t.Fatalf("rewrite manifest: %v", err)
	}
	station.ReconcileStations(root)
	changed, ok := station.NewStore().Get("reconcile-restore")
	if !ok || changed == running {
		t.Fatal("edited manifest did not restart the station")
	}
	if changed.Manifest.DisplayName != "Changed" {
		t.Fatalf("display name = %q, want Changed", changed.Manifest.DisplayName)
	}
}

// TestReconcileStationsKeepsSiblingWhenNewFileIsInvalid still starts the good manifest.
func TestReconcileStationsKeepsSiblingWhenNewFileIsInvalid(t *testing.T) {
	root := t.TempDir()
	writeManifest(t, filepath.Join(root, "alpha"), "alpha.goradio.yml", "reconcile-sibling", "Alpha")
	if err := os.MkdirAll(filepath.Join(root, "beta"), 0o755); err != nil {
		t.Fatalf("create station directory: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "beta", "beta.goradio.yml"), []byte("id: [\n"), 0o600); err != nil {
		t.Fatalf("write invalid manifest: %v", err)
	}
	station.ReconcileStations(root)
	stopStation(t, "reconcile-sibling")
	if _, ok := station.NewStore().Get("reconcile-sibling"); !ok {
		t.Fatal("valid manifest was skipped because another file was invalid")
	}
}

// TestDiscoverStationsStartsEarlierManifestBeforeInvalid keeps the station loaded
// before the bad file and still returns the error.
func TestDiscoverStationsStartsEarlierManifestBeforeInvalid(t *testing.T) {
	root := t.TempDir()
	writeManifest(t, filepath.Join(root, "alpha"), "alpha.goradio.yml", "reconcile-partial", "Alpha")
	if err := os.WriteFile(filepath.Join(root, "zeta.goradio.yml"), []byte("id: [\n"), 0o600); err != nil {
		t.Fatalf("write invalid manifest: %v", err)
	}
	if err := station.DiscoverStations(root); err == nil {
		t.Fatal("invalid manifest was accepted")
	}
	stopStation(t, "reconcile-partial")
	if _, ok := station.NewStore().Get("reconcile-partial"); !ok {
		t.Fatal("manifest before the invalid file was not registered")
	}
}

// TestReconcileStationsDropsMissingRoot removes stations when their tree is gone
// and leaves stations under a different root registered.
func TestReconcileStationsDropsMissingRoot(t *testing.T) {
	gone := t.TempDir()
	kept := t.TempDir()
	writeManifest(t, filepath.Join(gone, "alpha"), "alpha.goradio.yml", "reconcile-gone", "Gone")
	writeManifest(t, filepath.Join(kept, "beta"), "beta.goradio.yml", "reconcile-kept-root", "Kept")
	if err := station.DiscoverStations(gone); err != nil {
		t.Fatalf("discover gone root: %v", err)
	}
	if err := station.DiscoverStations(kept); err != nil {
		t.Fatalf("discover kept root: %v", err)
	}
	stopStation(t, "reconcile-gone")
	stopStation(t, "reconcile-kept-root")

	if err := os.RemoveAll(gone); err != nil {
		t.Fatalf("remove stations root: %v", err)
	}
	station.ReconcileStations(gone)
	if _, ok := station.NewStore().Get("reconcile-gone"); ok {
		t.Fatal("station stayed registered after its root was deleted")
	}
	keptStation, ok := station.NewStore().Get("reconcile-kept-root")
	if !ok {
		t.Fatal("station under a different root was removed")
	}

	station.ReconcileStations(gone)
	if _, ok := station.NewStore().Get("reconcile-gone"); ok {
		t.Fatal("deleted root registered the station again")
	}
	if got, ok := station.NewStore().Get("reconcile-kept-root"); !ok || got != keptStation {
		t.Fatal("second scan of a missing root replaced another station")
	}
}

// TestReconcileStationsDropsDeletedDirectory removes a station when its folder is deleted.
func TestReconcileStationsDropsDeletedDirectory(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "alpha")
	writeManifest(t, dir, "alpha.goradio.yml", "reconcile-dir", "Alpha")
	writeManifest(t, filepath.Join(root, "beta"), "beta.goradio.yml", "reconcile-dir-kept", "Beta")
	if err := station.DiscoverStations(root); err != nil {
		t.Fatalf("discover stations: %v", err)
	}
	stopStation(t, "reconcile-dir")
	stopStation(t, "reconcile-dir-kept")

	if err := os.RemoveAll(dir); err != nil {
		t.Fatalf("remove station directory: %v", err)
	}
	station.ReconcileStations(root)
	if _, ok := station.NewStore().Get("reconcile-dir"); ok {
		t.Fatal("deleted station directory stayed registered")
	}
	if _, ok := station.NewStore().Get("reconcile-dir-kept"); !ok {
		t.Fatal("unrelated station was removed")
	}
}

// TestReconcileStationsRejectsPluginDirOnEdit keeps the running station when the
// edited manifest points plugins_dir at a directory that is not there.
func TestReconcileStationsRejectsPluginDirOnEdit(t *testing.T) {
	root := t.TempDir()
	path := writeManifest(t, filepath.Join(root, "alpha"), "alpha.goradio.yml", "reconcile-plugins", "Plugins")
	if err := station.DiscoverStations(root); err != nil {
		t.Fatalf("discover stations: %v", err)
	}
	stopStation(t, "reconcile-plugins")
	running, ok := station.NewStore().Get("reconcile-plugins")
	if !ok {
		t.Fatal("station was not registered")
	}

	edited := append(manifestYAML("reconcile-plugins", "Plugins"), []byte("plugins_dir: nope\n")...)
	if err := os.WriteFile(path, edited, 0o600); err != nil {
		t.Fatalf("rewrite manifest: %v", err)
	}
	station.ReconcileStations(root)
	if got, ok := station.NewStore().Get("reconcile-plugins"); !ok || got != running {
		t.Fatal("invalid plugins_dir replaced the running station")
	}
}

// TestReconcileStationsSkipsUnreadableAlbumStillDropsOtherManifests removes a
// deleted manifest even when another station has an unreadable data directory.
func TestReconcileStationsSkipsUnreadableAlbumStillDropsOtherManifests(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("permission checks are not enforced for root")
	}
	root := t.TempDir()
	album := filepath.Join(root, "alpha", "locked-album")
	writeManifest(t, filepath.Join(root, "alpha"), "alpha.goradio.yml", "reconcile-album", "Alpha")
	writeManifest(t, filepath.Join(root, "beta"), "beta.goradio.yml", "reconcile-album-gone", "Beta")
	if err := os.Mkdir(album, 0o755); err != nil {
		t.Fatalf("create album: %v", err)
	}
	if err := station.DiscoverStations(root); err != nil {
		t.Fatalf("discover stations: %v", err)
	}
	stopStation(t, "reconcile-album")
	stopStation(t, "reconcile-album-gone")
	running, ok := station.NewStore().Get("reconcile-album")
	if !ok {
		t.Fatal("station with the locked album was not registered")
	}

	if err := os.Chmod(album, 0); err != nil {
		t.Fatalf("lock album: %v", err)
	}
	t.Cleanup(func() {
		_ = os.Chmod(album, 0o755)
	})
	if err := os.Remove(filepath.Join(root, "beta", "beta.goradio.yml")); err != nil {
		t.Fatalf("remove manifest: %v", err)
	}
	station.ReconcileStations(root)
	if got, ok := station.NewStore().Get("reconcile-album"); !ok || got != running {
		t.Fatal("unreadable album restarted the station")
	}
	if _, ok := station.NewStore().Get("reconcile-album-gone"); ok {
		t.Fatal("deleted manifest stayed registered while another album was unreadable")
	}
}

// TestReconcileStationsKeepsManifestInUnreadableDirectory does not drop a station
// whose folder cannot be listed, and still drops a deleted station beside it.
func TestReconcileStationsKeepsManifestInUnreadableDirectory(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("permission checks are not enforced for root")
	}
	root := t.TempDir()
	hidden := filepath.Join(root, "hidden")
	writeManifest(t, hidden, "hidden.goradio.yml", "reconcile-hidden", "Hidden")
	writeManifest(t, filepath.Join(root, "beta"), "beta.goradio.yml", "reconcile-hidden-gone", "Beta")
	if err := station.DiscoverStations(root); err != nil {
		t.Fatalf("discover stations: %v", err)
	}
	stopStation(t, "reconcile-hidden")
	stopStation(t, "reconcile-hidden-gone")

	if err := os.Chmod(hidden, 0); err != nil {
		t.Fatalf("lock station directory: %v", err)
	}
	t.Cleanup(func() {
		_ = os.Chmod(hidden, 0o755)
	})
	if err := os.Remove(filepath.Join(root, "beta", "beta.goradio.yml")); err != nil {
		t.Fatalf("remove manifest: %v", err)
	}
	station.ReconcileStations(root)
	if _, ok := station.NewStore().Get("reconcile-hidden"); !ok {
		t.Fatal("station was removed while its directory could not be listed")
	}
	if _, ok := station.NewStore().Get("reconcile-hidden-gone"); ok {
		t.Fatal("deleted manifest stayed registered")
	}
}

// TestDiscoverStationsRejectsMissingOrFileRoot fails startup when the root is
// not a directory.
func TestDiscoverStationsRejectsMissingOrFileRoot(t *testing.T) {
	if err := station.DiscoverStations(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Fatal("missing stations root was accepted")
	}
	file := filepath.Join(t.TempDir(), "not-a-directory")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatalf("write file: %v", err)
	}
	if err := station.DiscoverStations(file); err == nil {
		t.Fatal("stations root file was accepted")
	}
}

// TestReconcileStationsDropsRootReplacedByFile removes stations when the root
// path is no longer a directory and leaves another root alone.
func TestReconcileStationsDropsRootReplacedByFile(t *testing.T) {
	replaced := t.TempDir()
	kept := t.TempDir()
	writeManifest(t, filepath.Join(replaced, "alpha"), "alpha.goradio.yml", "reconcile-file-root", "Gone")
	writeManifest(t, filepath.Join(kept, "beta"), "beta.goradio.yml", "reconcile-file-root-kept", "Kept")
	if err := station.DiscoverStations(replaced); err != nil {
		t.Fatalf("discover replaced root: %v", err)
	}
	if err := station.DiscoverStations(kept); err != nil {
		t.Fatalf("discover kept root: %v", err)
	}
	stopStation(t, "reconcile-file-root")
	stopStation(t, "reconcile-file-root-kept")
	keptStation, ok := station.NewStore().Get("reconcile-file-root-kept")
	if !ok {
		t.Fatal("kept station was not registered")
	}

	if err := os.RemoveAll(replaced); err != nil {
		t.Fatalf("remove stations root: %v", err)
	}
	if err := os.WriteFile(replaced, []byte("x"), 0o600); err != nil {
		t.Fatalf("replace root with file: %v", err)
	}
	station.ReconcileStations(replaced)
	if _, ok := station.NewStore().Get("reconcile-file-root"); ok {
		t.Fatal("station stayed registered after its root became a file")
	}
	if got, ok := station.NewStore().Get("reconcile-file-root-kept"); !ok || got != keptStation {
		t.Fatal("another stations root was changed")
	}
}

// TestReconcileStationsKeepsStationsWhenRootIsUnreadable does not drop a tree
// whose top directory cannot be listed.
func TestReconcileStationsKeepsStationsWhenRootIsUnreadable(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("permission checks are not enforced for root")
	}
	root := t.TempDir()
	writeManifest(t, filepath.Join(root, "alpha"), "alpha.goradio.yml", "reconcile-locked-root", "Alpha")
	if err := station.DiscoverStations(root); err != nil {
		t.Fatalf("discover stations: %v", err)
	}
	stopStation(t, "reconcile-locked-root")
	running, ok := station.NewStore().Get("reconcile-locked-root")
	if !ok {
		t.Fatal("station was not registered")
	}

	if err := os.Chmod(root, 0); err != nil {
		t.Fatalf("lock stations root: %v", err)
	}
	t.Cleanup(func() {
		_ = os.Chmod(root, 0o755)
	})
	station.ReconcileStations(root)
	if got, ok := station.NewStore().Get("reconcile-locked-root"); !ok || got != running {
		t.Fatal("unreadable stations root dropped or restarted the station")
	}
}

// TestReconcileStationsMoreFileChanges covers renames, saves, duplicates, and unreadable files.
func TestReconcileStationsMoreFileChanges(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "alpha")
	path := writeManifest(t, dir, "alpha.goradio.yml", "reconcile-more", "Alpha")
	writeManifest(t, filepath.Join(root, "copy"), "copy.goradio.yml", "reconcile-more", "Copy")
	if err := os.WriteFile(filepath.Join(root, "notes.yml"), manifestYAML("reconcile-not-a-station", "Notes"), 0o600); err != nil {
		t.Fatalf("write unrelated yaml: %v", err)
	}
	if err := station.DiscoverStations(root); err != nil {
		t.Fatalf("discover stations: %v", err)
	}
	stopStation(t, "reconcile-more")
	stopStation(t, "reconcile-more-split")
	stopStation(t, "reconcile-case")
	running, ok := station.NewStore().Get("reconcile-more")
	if !ok {
		t.Fatal("station was not registered")
	}
	if _, ok := station.NewStore().Get("reconcile-not-a-station"); ok {
		t.Fatal("unrelated yaml was registered")
	}

	// Rewriting the same bytes, including an editor rename onto the path, must not restart.
	same, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read manifest: %v", err)
	}
	if err := os.WriteFile(path, same, 0o600); err != nil {
		t.Fatalf("rewrite manifest: %v", err)
	}
	station.ReconcileStations(root)
	if got, ok := station.NewStore().Get("reconcile-more"); !ok || got != running {
		t.Fatal("identical rewrite restarted the station")
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, same, 0o600); err != nil {
		t.Fatalf("write temp manifest: %v", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		t.Fatalf("rename manifest into place: %v", err)
	}
	station.ReconcileStations(root)
	if got, ok := station.NewStore().Get("reconcile-more"); !ok || got != running {
		t.Fatal("rename of identical bytes restarted the station")
	}

	// A second invalid document, not just a repeat of the first, keeps the station.
	if err := os.WriteFile(path, []byte("id: [\n"), 0o600); err != nil {
		t.Fatalf("write invalid manifest: %v", err)
	}
	station.ReconcileStations(root)
	if err := os.WriteFile(path, []byte(":\n"), 0o600); err != nil {
		t.Fatalf("write second invalid manifest: %v", err)
	}
	station.ReconcileStations(root)
	if got, ok := station.NewStore().Get("reconcile-more"); !ok || got != running {
		t.Fatal("second invalid manifest replaced the running station")
	}

	// The skipped duplicate can become its own station when its id changes.
	if err := os.WriteFile(filepath.Join(root, "copy", "copy.goradio.yml"), manifestYAML("reconcile-more-split", "Split"), 0o600); err != nil {
		t.Fatalf("rewrite duplicate: %v", err)
	}
	station.ReconcileStations(root)
	if got, ok := station.NewStore().Get("reconcile-more"); !ok || got != running {
		t.Fatal("splitting a duplicate restarted the original station")
	}
	split, ok := station.NewStore().Get("reconcile-more-split")
	if !ok {
		t.Fatal("duplicate was not registered after its id changed")
	}
	if split.Manifest.DisplayName != "Split" {
		t.Fatalf("display name = %q, want Split", split.Manifest.DisplayName)
	}

	// Moving the file to a new path restarts that station from the new manifest.
	if err := os.Remove(path); err != nil {
		t.Fatalf("remove manifest: %v", err)
	}
	movedDir := filepath.Join(root, "moved")
	if err := os.MkdirAll(movedDir, 0o755); err != nil {
		t.Fatalf("create moved directory: %v", err)
	}
	songs := filepath.Join(movedDir, "songs")
	if err := os.MkdirAll(songs, 0o755); err != nil {
		t.Fatalf("create songs directory: %v", err)
	}
	moved := []byte("id: reconcile-more\n" +
		"display_name: Moved\n" +
		"root_data_dir: songs\n" +
		"artwork: {}\n" +
		"audio_stream: {}\n")
	if err := os.WriteFile(filepath.Join(movedDir, "MiXeD.GoRadio.YmL"), moved, 0o600); err != nil {
		t.Fatalf("write moved manifest: %v", err)
	}
	station.ReconcileStations(root)
	reloaded, ok := station.NewStore().Get("reconcile-more")
	if !ok {
		t.Fatal("moved manifest was not registered")
	}
	if reloaded == running {
		t.Fatal("moved manifest kept the previous station")
	}
	if reloaded.Manifest.DisplayName != "Moved" {
		t.Fatalf("display name = %q, want Moved", reloaded.Manifest.DisplayName)
	}
	if reloaded.Manifest.RootDataDir != songs {
		t.Fatalf("root data directory = %q, want %q", reloaded.Manifest.RootDataDir, songs)
	}

	// A new manifest that cannot be read yet is picked up once it is readable.
	if os.Geteuid() != 0 {
		locked := filepath.Join(root, "locked.goradio.yml")
		if err := os.WriteFile(locked, manifestYAML("reconcile-case", "Locked"), 0o600); err != nil {
			t.Fatalf("write locked manifest: %v", err)
		}
		if err := os.Chmod(locked, 0); err != nil {
			t.Fatalf("lock manifest: %v", err)
		}
		t.Cleanup(func() {
			_ = os.Chmod(locked, 0o600)
		})
		station.ReconcileStations(root)
		if _, ok := station.NewStore().Get("reconcile-case"); ok {
			t.Fatal("unreadable manifest was registered")
		}
		if err := os.Chmod(locked, 0o600); err != nil {
			t.Fatalf("unlock manifest: %v", err)
		}
		station.ReconcileStations(root)
		if _, ok := station.NewStore().Get("reconcile-case"); !ok {
			t.Fatal("manifest was not registered after it became readable")
		}
	}
}

// TestReconcileStationsConcurrentScans keeps one station through overlapping scans.
func TestReconcileStationsConcurrentScans(t *testing.T) {
	root := t.TempDir()
	writeManifest(t, filepath.Join(root, "alpha"), "alpha.goradio.yml", "reconcile-concurrent", "Alpha")
	if err := station.DiscoverStations(root); err != nil {
		t.Fatalf("discover stations: %v", err)
	}
	stopStation(t, "reconcile-concurrent")
	running, ok := station.NewStore().Get("reconcile-concurrent")
	if !ok {
		t.Fatal("station was not registered")
	}

	done := make(chan struct{})
	for range 2 {
		go func() {
			for range 20 {
				station.ReconcileStations(root)
			}
			done <- struct{}{}
		}()
	}
	for range 2 {
		<-done
	}
	if got, ok := station.NewStore().Get("reconcile-concurrent"); !ok || got != running {
		t.Fatal("overlapping scans replaced the station")
	}
}

// TestWatchStationsDropsDeletedManifest removes a station after its file disappears.
func TestWatchStationsDropsDeletedManifest(t *testing.T) {
	root := t.TempDir()
	path := writeManifest(t, filepath.Join(root, "live"), "live.goradio.yml", "reconcile-watch-gone", "Live")
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		station.WatchStations(ctx, root, 20*time.Millisecond)
	}()
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Error("watch did not stop")
		}
		loaded, ok := station.NewStore().Get("reconcile-watch-gone")
		if !ok {
			return
		}
		station.NewStore().Remove("reconcile-watch-gone")
		loaded.Stop()
	})

	deadline := time.Now().Add(2 * time.Second)
	for {
		if _, ok := station.NewStore().Get("reconcile-watch-gone"); ok {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("watch did not load the manifest")
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err := os.Remove(path); err != nil {
		t.Fatalf("remove manifest: %v", err)
	}
	deadline = time.Now().Add(2 * time.Second)
	for {
		if _, ok := station.NewStore().Get("reconcile-watch-gone"); !ok {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("watch left the deleted station registered")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// TestWatchStationsAppliesEdits restarts a station when the watcher sees a new manifest.
func TestWatchStationsAppliesEdits(t *testing.T) {
	root := t.TempDir()
	path := writeManifest(t, filepath.Join(root, "live"), "live.goradio.yml", "reconcile-watch-edit", "Live")
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		station.WatchStations(ctx, root, 20*time.Millisecond)
	}()
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Error("watch did not stop")
		}
		loaded, ok := station.NewStore().Get("reconcile-watch-edit")
		if !ok {
			return
		}
		station.NewStore().Remove("reconcile-watch-edit")
		loaded.Stop()
	})

	deadline := time.Now().Add(2 * time.Second)
	for {
		loaded, ok := station.NewStore().Get("reconcile-watch-edit")
		if ok && loaded.Manifest != nil && loaded.Manifest.DisplayName == "Live" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("watch did not load the manifest")
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err := os.WriteFile(path, manifestYAML("reconcile-watch-edit", "Edited"), 0o600); err != nil {
		t.Fatalf("rewrite manifest: %v", err)
	}
	deadline = time.Now().Add(2 * time.Second)
	for {
		loaded, ok := station.NewStore().Get("reconcile-watch-edit")
		if ok && loaded.Manifest != nil && loaded.Manifest.DisplayName == "Edited" {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("watch did not apply the edited manifest")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// TestReconcileStationsReloadsRecreatedRoot starts a station again after its
// tree was deleted and created once more.
func TestReconcileStationsReloadsRecreatedRoot(t *testing.T) {
	root := t.TempDir()
	writeManifest(t, filepath.Join(root, "alpha"), "alpha.goradio.yml", "reconcile-recreate", "First")
	if err := station.DiscoverStations(root); err != nil {
		t.Fatalf("discover stations: %v", err)
	}
	stopStation(t, "reconcile-recreate")
	first, ok := station.NewStore().Get("reconcile-recreate")
	if !ok {
		t.Fatal("station was not registered")
	}

	if err := os.RemoveAll(root); err != nil {
		t.Fatalf("remove stations root: %v", err)
	}
	station.ReconcileStations(root)
	if _, ok := station.NewStore().Get("reconcile-recreate"); ok {
		t.Fatal("station stayed registered after its root was deleted")
	}

	if err := os.MkdirAll(filepath.Join(root, "alpha"), 0o755); err != nil {
		t.Fatalf("recreate station directory: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "alpha", "alpha.goradio.yml"), manifestYAML("reconcile-recreate", "Second"), 0o600); err != nil {
		t.Fatalf("write manifest: %v", err)
	}
	station.ReconcileStations(root)
	second, ok := station.NewStore().Get("reconcile-recreate")
	if !ok {
		t.Fatal("recreated manifest was not registered")
	}
	if second == first {
		t.Fatal("recreated manifest kept the stopped station")
	}
	if second.Manifest.DisplayName != "Second" {
		t.Fatalf("display name = %q, want Second", second.Manifest.DisplayName)
	}
}

// TestReconcileStationsLoadsRootAfterItWasAFile scans again once the path is a directory.
func TestReconcileStationsLoadsRootAfterItWasAFile(t *testing.T) {
	root := t.TempDir()
	writeManifest(t, filepath.Join(root, "alpha"), "alpha.goradio.yml", "reconcile-file-then-dir", "First")
	if err := station.DiscoverStations(root); err != nil {
		t.Fatalf("discover stations: %v", err)
	}
	stopStation(t, "reconcile-file-then-dir")

	if err := os.RemoveAll(root); err != nil {
		t.Fatalf("remove stations root: %v", err)
	}
	if err := os.WriteFile(root, []byte("x"), 0o600); err != nil {
		t.Fatalf("replace root with file: %v", err)
	}
	station.ReconcileStations(root)
	if _, ok := station.NewStore().Get("reconcile-file-then-dir"); ok {
		t.Fatal("station stayed registered after its root became a file")
	}

	if err := os.Remove(root); err != nil {
		t.Fatalf("remove root file: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(root, "beta"), 0o755); err != nil {
		t.Fatalf("recreate stations root: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "beta", "beta.goradio.yml"), manifestYAML("reconcile-file-then-dir", "Back"), 0o600); err != nil {
		t.Fatalf("write manifest: %v", err)
	}
	station.ReconcileStations(root)
	loaded, ok := station.NewStore().Get("reconcile-file-then-dir")
	if !ok {
		t.Fatal("manifest was not registered after the root became a directory again")
	}
	if loaded.Manifest.DisplayName != "Back" {
		t.Fatalf("display name = %q, want Back", loaded.Manifest.DisplayName)
	}
}

// TestReconcileStationsAppliesStreamAndKeepsBadSpeed reloads a bitrate change
// and ignores a playback_speed the manifest parser rejects.
func TestReconcileStationsAppliesStreamAndKeepsBadSpeed(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "alpha")
	path := writeManifest(t, dir, "alpha.goradio.yml", "reconcile-stream", "Stream")
	if err := station.DiscoverStations(root); err != nil {
		t.Fatalf("discover stations: %v", err)
	}
	stopStation(t, "reconcile-stream")
	running, ok := station.NewStore().Get("reconcile-stream")
	if !ok {
		t.Fatal("station was not registered")
	}

	updated := []byte(`id: reconcile-stream
display_name: Stream
root_data_dir: .
artwork: {}
audio_stream:
  bitrate: "128"
`)
	if err := os.WriteFile(path, updated, 0o600); err != nil {
		t.Fatalf("rewrite manifest: %v", err)
	}
	station.ReconcileStations(root)
	reloaded, ok := station.NewStore().Get("reconcile-stream")
	if !ok || reloaded == running {
		t.Fatal("bitrate change did not restart the station")
	}
	stream := reloaded.Manifest.DefaultAudioStream()
	if stream == nil || stream.Bitrate != atypes.Bitrate128 {
		t.Fatalf("bitrate = %+v, want 128", stream)
	}

	badSpeed := append(updated, []byte("playback_speed: 0\n")...)
	if err := os.WriteFile(path, badSpeed, 0o600); err != nil {
		t.Fatalf("write invalid playback speed: %v", err)
	}
	station.ReconcileStations(root)
	if got, ok := station.NewStore().Get("reconcile-stream"); !ok || got != reloaded {
		t.Fatal("invalid playback_speed replaced the running station")
	}
}

// TestReconcileStationsRecoversFromIDCollision lets a blocked rename proceed
// once the station that owned the id is gone, and a duplicate display-name
// edit does not restart the winner.
func TestReconcileStationsRecoversFromIDCollision(t *testing.T) {
	root := t.TempDir()
	writeManifest(t, filepath.Join(root, "alpha"), "alpha.goradio.yml", "reconcile-owner", "Owner")
	mover := writeManifest(t, filepath.Join(root, "beta"), "beta.goradio.yml", "reconcile-mover", "Mover")
	writeManifest(t, filepath.Join(root, "copy"), "copy.goradio.yml", "reconcile-owner", "Copy")
	if err := station.DiscoverStations(root); err != nil {
		t.Fatalf("discover stations: %v", err)
	}
	stopStation(t, "reconcile-owner")
	stopStation(t, "reconcile-mover")
	owner, ok := station.NewStore().Get("reconcile-owner")
	if !ok {
		t.Fatal("owner was not registered")
	}
	moverStation, ok := station.NewStore().Get("reconcile-mover")
	if !ok {
		t.Fatal("mover was not registered")
	}

	if err := os.WriteFile(filepath.Join(root, "copy", "copy.goradio.yml"), manifestYAML("reconcile-owner", "Copy Edited"), 0o600); err != nil {
		t.Fatalf("rewrite duplicate: %v", err)
	}
	station.ReconcileStations(root)
	if got, ok := station.NewStore().Get("reconcile-owner"); !ok || got != owner {
		t.Fatal("duplicate display name edit restarted the owner")
	}

	if err := os.WriteFile(mover, manifestYAML("reconcile-owner", "Stolen"), 0o600); err != nil {
		t.Fatalf("rewrite mover: %v", err)
	}
	station.ReconcileStations(root)
	if got, ok := station.NewStore().Get("reconcile-owner"); !ok || got != owner {
		t.Fatal("blocked id change replaced the owner")
	}
	if got, ok := station.NewStore().Get("reconcile-mover"); !ok || got != moverStation {
		t.Fatal("blocked id change stopped the mover")
	}

	if err := os.Remove(filepath.Join(root, "alpha", "alpha.goradio.yml")); err != nil {
		t.Fatalf("remove owner manifest: %v", err)
	}
	station.ReconcileStations(root)
	if _, ok := station.NewStore().Get("reconcile-mover"); ok {
		t.Fatal("mover id stayed registered after the rename could proceed")
	}
	taken, ok := station.NewStore().Get("reconcile-owner")
	if !ok {
		t.Fatal("renamed station was not registered after the owner file was deleted")
	}
	if taken == owner || taken == moverStation {
		t.Fatal("renamed station kept a previous station value")
	}
	if taken.Manifest.DisplayName != "Stolen" {
		t.Fatalf("display name = %q, want Stolen", taken.Manifest.DisplayName)
	}
}

// TestReconcileStationsIgnoresEmptyFileAndManifestDirectory still loads real
// manifests when a sibling file is empty and a directory uses a manifest name.
func TestReconcileStationsIgnoresEmptyFileAndManifestDirectory(t *testing.T) {
	root := t.TempDir()
	writeManifest(t, filepath.Join(root, "alpha"), "alpha.goradio.yml", "reconcile-real", "Real")
	if err := os.WriteFile(filepath.Join(root, "empty.goradio.yml"), nil, 0o600); err != nil {
		t.Fatalf("write empty manifest: %v", err)
	}
	nested := filepath.Join(root, "skip.goradio.yml", "inside")
	writeManifest(t, nested, "inside.goradio.yml", "reconcile-nested", "Nested")
	station.ReconcileStations(root)
	stopStation(t, "reconcile-real")
	stopStation(t, "reconcile-nested")

	real, ok := station.NewStore().Get("reconcile-real")
	if !ok {
		t.Fatal("valid manifest was skipped")
	}
	nestedStation, ok := station.NewStore().Get("reconcile-nested")
	if !ok {
		t.Fatal("manifest inside a directory named like a manifest was not registered")
	}
	if nestedStation == real {
		t.Fatal("nested manifest reused the other station")
	}

	station.ReconcileStations(root)
	if got, ok := station.NewStore().Get("reconcile-real"); !ok || got != real {
		t.Fatal("empty manifest restarted the valid station on the next scan")
	}
	if got, ok := station.NewStore().Get("reconcile-nested"); !ok || got != nestedStation {
		t.Fatal("second scan restarted the nested station")
	}
}

// TestReconcileStationsUnlocksManifestThenAppliesEdit keeps a station while its
// file cannot be read, then reloads once the file is readable and changed.
func TestReconcileStationsUnlocksManifestThenAppliesEdit(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("permission checks are not enforced for root")
	}
	root := t.TempDir()
	path := writeManifest(t, filepath.Join(root, "alpha"), "alpha.goradio.yml", "reconcile-unlock", "Locked")
	if err := station.DiscoverStations(root); err != nil {
		t.Fatalf("discover stations: %v", err)
	}
	stopStation(t, "reconcile-unlock")
	running, ok := station.NewStore().Get("reconcile-unlock")
	if !ok {
		t.Fatal("station was not registered")
	}

	if err := os.Chmod(path, 0); err != nil {
		t.Fatalf("lock manifest: %v", err)
	}
	t.Cleanup(func() {
		_ = os.Chmod(path, 0o600)
	})
	station.ReconcileStations(root)
	if got, ok := station.NewStore().Get("reconcile-unlock"); !ok || got != running {
		t.Fatal("unreadable manifest replaced the running station")
	}

	if err := os.Chmod(path, 0o600); err != nil {
		t.Fatalf("unlock manifest: %v", err)
	}
	if err := os.WriteFile(path, manifestYAML("reconcile-unlock", "Unlocked"), 0o600); err != nil {
		t.Fatalf("rewrite manifest: %v", err)
	}
	station.ReconcileStations(root)
	unlocked, ok := station.NewStore().Get("reconcile-unlock")
	if !ok || unlocked == running {
		t.Fatal("edited manifest did not restart the station after it became readable")
	}
	if unlocked.Manifest.DisplayName != "Unlocked" {
		t.Fatalf("display name = %q, want Unlocked", unlocked.Manifest.DisplayName)
	}
}

// TestReconcileStationsFollowsSymlinkedRoot treats a symlink and its target as one tree.
func TestReconcileStationsFollowsSymlinkedRoot(t *testing.T) {
	real := t.TempDir()
	link := filepath.Join(t.TempDir(), "stations")
	if err := os.Symlink(real, link); err != nil {
		t.Fatalf("symlink stations root: %v", err)
	}
	manifestPath := writeManifest(t, filepath.Join(real, "alpha"), "alpha.goradio.yml", "reconcile-link-root", "Linked")
	if err := station.DiscoverStations(link); err != nil {
		t.Fatalf("discover symlinked root: %v", err)
	}
	stopStation(t, "reconcile-link-root")
	running, ok := station.NewStore().Get("reconcile-link-root")
	if !ok {
		t.Fatal("manifest through a symlinked root was not registered")
	}

	station.ReconcileStations(real)
	if got, ok := station.NewStore().Get("reconcile-link-root"); !ok || got != running {
		t.Fatal("scanning the real path restarted the station")
	}
	if err := os.WriteFile(manifestPath, manifestYAML("reconcile-link-root", "Edited"), 0o600); err != nil {
		t.Fatalf("rewrite manifest: %v", err)
	}
	station.ReconcileStations(link)
	edited, ok := station.NewStore().Get("reconcile-link-root")
	if !ok || edited == running {
		t.Fatal("edit through the symlink did not restart the station")
	}
	if edited.Manifest.DisplayName != "Edited" {
		t.Fatalf("display name = %q, want Edited", edited.Manifest.DisplayName)
	}

	if err := os.Remove(link); err != nil {
		t.Fatalf("remove stations symlink: %v", err)
	}
	station.ReconcileStations(link)
	if _, ok := station.NewStore().Get("reconcile-link-root"); ok {
		t.Fatal("station stayed registered after its symlink root was removed")
	}
	if _, err := os.Stat(manifestPath); err != nil {
		t.Fatalf("manifest file = %v, want it to remain on disk", err)
	}
	station.ReconcileStations(real)
	restored, ok := station.NewStore().Get("reconcile-link-root")
	if !ok {
		t.Fatal("manifest was not registered from the real path")
	}
	if restored.Manifest.DisplayName != "Edited" {
		t.Fatalf("display name = %q, want Edited", restored.Manifest.DisplayName)
	}
}

// TestReconcileStationsFollowsSymlinkedStationDir loads a station folder that
// lives outside the root and drops it when the link is removed.
func TestReconcileStationsFollowsSymlinkedStationDir(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	manifestPath := writeManifest(t, outside, "station.goradio.yml", "reconcile-link-dir", "Outside")
	link := filepath.Join(root, "linked")
	if err := os.Symlink(outside, link); err != nil {
		t.Fatalf("symlink station directory: %v", err)
	}
	if err := station.DiscoverStations(root); err != nil {
		t.Fatalf("discover stations: %v", err)
	}
	stopStation(t, "reconcile-link-dir")
	running, ok := station.NewStore().Get("reconcile-link-dir")
	if !ok {
		t.Fatal("symlinked station directory was not registered")
	}

	// The directory and the file symlink describe the same id. One station stays.
	station.ReconcileStations(root)
	if got, ok := station.NewStore().Get("reconcile-link-dir"); !ok || got != running {
		t.Fatal("second scan restarted the symlinked station")
	}

	if err := os.Remove(link); err != nil {
		t.Fatalf("remove station symlink: %v", err)
	}
	station.ReconcileStations(root)
	if _, ok := station.NewStore().Get("reconcile-link-dir"); ok {
		t.Fatal("station stayed registered after its symlinks were removed")
	}
	if _, err := os.Stat(manifestPath); err != nil {
		t.Fatalf("outside manifest = %v, want it to remain on disk", err)
	}
}

// TestReconcileStationsFollowsSymlinkedManifestFile loads a manifest through a
// file symlink and drops the station when that link is removed.
func TestReconcileStationsFollowsSymlinkedManifestFile(t *testing.T) {
	root := t.TempDir()
	outside := filepath.Join(t.TempDir(), "hidden.goradio.yml")
	if err := os.WriteFile(outside, manifestYAML("reconcile-link-file", "Alias"), 0o600); err != nil {
		t.Fatalf("write manifest: %v", err)
	}
	alias := filepath.Join(root, "alias.goradio.yml")
	if err := os.Symlink(outside, alias); err != nil {
		t.Fatalf("symlink manifest: %v", err)
	}
	if err := station.DiscoverStations(root); err != nil {
		t.Fatalf("discover stations: %v", err)
	}
	stopStation(t, "reconcile-link-file")
	if _, ok := station.NewStore().Get("reconcile-link-file"); !ok {
		t.Fatal("symlinked manifest was not registered")
	}
	if err := os.Remove(alias); err != nil {
		t.Fatalf("remove manifest symlink: %v", err)
	}
	station.ReconcileStations(root)
	if _, ok := station.NewStore().Get("reconcile-link-file"); ok {
		t.Fatal("station stayed registered after its file symlink was removed")
	}
	if _, err := os.Stat(outside); err != nil {
		t.Fatalf("target manifest = %v, want it to remain on disk", err)
	}
}

// TestReconcileStationsSkipsSymlinksIntoTheSameTree does not follow a link back
// to the stations root or import a sibling of that root.
func TestReconcileStationsSkipsSymlinksIntoTheSameTree(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "stations")
	writeManifest(t, filepath.Join(parent, "other"), "other.goradio.yml", "reconcile-sibling-skip", "Sibling")
	writeManifest(t, filepath.Join(root, "alpha"), "alpha.goradio.yml", "reconcile-loop-ok", "Loop")
	if err := os.Symlink(parent, filepath.Join(root, "up")); err != nil {
		t.Fatalf("symlink to parent: %v", err)
	}
	if err := os.Symlink(root, filepath.Join(root, "loop")); err != nil {
		t.Fatalf("symlink to root: %v", err)
	}
	if err := os.Symlink("alpha", filepath.Join(root, "alias")); err != nil {
		t.Fatalf("symlink to station directory: %v", err)
	}
	if err := station.DiscoverStations(root); err != nil {
		t.Fatalf("discover stations: %v", err)
	}
	stopStation(t, "reconcile-loop-ok")
	stopStation(t, "reconcile-sibling-skip")
	running, ok := station.NewStore().Get("reconcile-loop-ok")
	if !ok {
		t.Fatal("station inside the root was not registered")
	}
	if _, ok := station.NewStore().Get("reconcile-sibling-skip"); ok {
		t.Fatal("symlink to the parent registered a sibling manifest")
	}
	station.ReconcileStations(root + string(filepath.Separator))
	if got, ok := station.NewStore().Get("reconcile-loop-ok"); !ok || got != running {
		t.Fatal("trailing slash on the root restarted the station")
	}
}

// TestReconcileStationsReadsBothSuffixesAndReplacesFileWithDirectory loads a
// manifest at the top of the root and drops it when that path becomes a directory.
func TestReconcileStationsReadsBothSuffixesAndReplacesFileWithDirectory(t *testing.T) {
	root := t.TempDir()
	yml := filepath.Join(root, "a.goradio.yml")
	yamlPath := filepath.Join(root, "b.goradio.yaml")
	if err := os.WriteFile(yml, manifestYAML("reconcile-suffix-yml", "YML"), 0o600); err != nil {
		t.Fatalf("write yml: %v", err)
	}
	if err := os.WriteFile(yamlPath, manifestYAML("reconcile-suffix-yaml", "YAML"), 0o600); err != nil {
		t.Fatalf("write yaml: %v", err)
	}
	if err := station.DiscoverStations(root + string(filepath.Separator)); err != nil {
		t.Fatalf("discover stations: %v", err)
	}
	stopStation(t, "reconcile-suffix-yml")
	stopStation(t, "reconcile-suffix-yaml")
	stopStation(t, "reconcile-suffix-nested")
	if _, ok := station.NewStore().Get("reconcile-suffix-yml"); !ok {
		t.Fatal("yml manifest was not registered")
	}
	if _, ok := station.NewStore().Get("reconcile-suffix-yaml"); !ok {
		t.Fatal("yaml manifest was not registered")
	}

	if err := os.Remove(yml); err != nil {
		t.Fatalf("remove manifest file: %v", err)
	}
	if err := os.Mkdir(yml, 0o755); err != nil {
		t.Fatalf("replace manifest with directory: %v", err)
	}
	if err := os.WriteFile(filepath.Join(yml, "inside.goradio.yml"), manifestYAML("reconcile-suffix-nested", "Nested"), 0o600); err != nil {
		t.Fatalf("write nested manifest: %v", err)
	}
	station.ReconcileStations(root)
	if _, ok := station.NewStore().Get("reconcile-suffix-yml"); ok {
		t.Fatal("manifest stayed registered after its path became a directory")
	}
	if _, ok := station.NewStore().Get("reconcile-suffix-yaml"); !ok {
		t.Fatal("unrelated yaml manifest was removed")
	}
	nested, ok := station.NewStore().Get("reconcile-suffix-nested")
	if !ok {
		t.Fatal("manifest inside the replacement directory was not registered")
	}
	if nested.Manifest.DisplayName != "Nested" {
		t.Fatalf("display name = %q, want Nested", nested.Manifest.DisplayName)
	}
}

// TestReconcileStationsRestoresIDAfterCollision reloads a station when its file
// returns to the original id, and leaves the other station running.
func TestReconcileStationsRestoresIDAfterCollision(t *testing.T) {
	root := t.TempDir()
	ownerPath := writeManifest(t, filepath.Join(root, "alpha"), "alpha.goradio.yml", "reconcile-restore-owner", "Owner")
	moverPath := writeManifest(t, filepath.Join(root, "beta"), "beta.goradio.yml", "reconcile-restore-mover", "Mover")
	if err := station.DiscoverStations(root); err != nil {
		t.Fatalf("discover stations: %v", err)
	}
	stopStation(t, "reconcile-restore-owner")
	stopStation(t, "reconcile-restore-mover")
	owner, ok := station.NewStore().Get("reconcile-restore-owner")
	if !ok {
		t.Fatal("owner was not registered")
	}
	mover, ok := station.NewStore().Get("reconcile-restore-mover")
	if !ok {
		t.Fatal("mover was not registered")
	}
	original, err := os.ReadFile(moverPath)
	if err != nil {
		t.Fatalf("read mover manifest: %v", err)
	}

	if err := os.WriteFile(moverPath, manifestYAML("reconcile-restore-owner", "Stolen"), 0o600); err != nil {
		t.Fatalf("rewrite mover: %v", err)
	}
	station.ReconcileStations(root)
	if err := os.WriteFile(moverPath, original, 0o600); err != nil {
		t.Fatalf("restore mover manifest: %v", err)
	}
	station.ReconcileStations(root)
	if got, ok := station.NewStore().Get("reconcile-restore-owner"); !ok || got != owner {
		t.Fatal("restoring the mover changed the owner")
	}
	if got, ok := station.NewStore().Get("reconcile-restore-mover"); !ok || got != mover {
		t.Fatal("restoring the original bytes restarted the mover")
	}

	if err := os.WriteFile(moverPath, manifestYAML("reconcile-restore-mover", "Restored"), 0o600); err != nil {
		t.Fatalf("rewrite mover again: %v", err)
	}
	station.ReconcileStations(root)
	if got, ok := station.NewStore().Get("reconcile-restore-owner"); !ok || got != owner {
		t.Fatal("mover edit restarted the owner")
	}
	restored, ok := station.NewStore().Get("reconcile-restore-mover")
	if !ok || restored == mover {
		t.Fatal("mover edit did not restart that station")
	}
	if restored.Manifest.DisplayName != "Restored" {
		t.Fatalf("display name = %q, want Restored", restored.Manifest.DisplayName)
	}
	if _, err := os.Stat(ownerPath); err != nil {
		t.Fatalf("owner manifest = %v", err)
	}
}

// TestReconcileStationsSwapsIDs exchanges two station ids in one scan and
// leaves a station put when two files ask for the same id.
func TestReconcileStationsSwapsIDs(t *testing.T) {
	root := t.TempDir()
	alpha := writeManifest(t, filepath.Join(root, "alpha"), "alpha.goradio.yml", "reconcile-swap-a", "A")
	beta := writeManifest(t, filepath.Join(root, "beta"), "beta.goradio.yml", "reconcile-swap-b", "B")
	if err := station.DiscoverStations(root); err != nil {
		t.Fatalf("discover stations: %v", err)
	}
	stopStation(t, "reconcile-swap-a")
	stopStation(t, "reconcile-swap-b")
	stopStation(t, "reconcile-swap-shared")
	firstA, ok := station.NewStore().Get("reconcile-swap-a")
	if !ok {
		t.Fatal("station A was not registered")
	}
	firstB, ok := station.NewStore().Get("reconcile-swap-b")
	if !ok {
		t.Fatal("station B was not registered")
	}

	if err := os.WriteFile(alpha, manifestYAML("reconcile-swap-b", "From A"), 0o600); err != nil {
		t.Fatalf("rewrite A: %v", err)
	}
	if err := os.WriteFile(beta, manifestYAML("reconcile-swap-a", "From B"), 0o600); err != nil {
		t.Fatalf("rewrite B: %v", err)
	}
	station.ReconcileStations(root)
	swappedA, ok := station.NewStore().Get("reconcile-swap-a")
	if !ok || swappedA == firstA || swappedA == firstB {
		t.Fatal("swapped id A was not registered as a new station")
	}
	if swappedA.Manifest.DisplayName != "From B" {
		t.Fatalf("id A display name = %q, want From B", swappedA.Manifest.DisplayName)
	}
	swappedB, ok := station.NewStore().Get("reconcile-swap-b")
	if !ok || swappedB == firstA || swappedB == firstB {
		t.Fatal("swapped id B was not registered as a new station")
	}
	if swappedB.Manifest.DisplayName != "From A" {
		t.Fatalf("id B display name = %q, want From A", swappedB.Manifest.DisplayName)
	}

	// Both files ask for a new id. The first path keeps it; the other station stays.
	if err := os.WriteFile(alpha, manifestYAML("reconcile-swap-shared", "Shared A"), 0o600); err != nil {
		t.Fatalf("rewrite A onto one id: %v", err)
	}
	if err := os.WriteFile(beta, manifestYAML("reconcile-swap-shared", "Shared B"), 0o600); err != nil {
		t.Fatalf("rewrite B onto one id: %v", err)
	}
	station.ReconcileStations(root)
	shared, ok := station.NewStore().Get("reconcile-swap-shared")
	if !ok {
		t.Fatal("shared id was not registered")
	}
	if shared.Manifest.DisplayName != "Shared A" {
		t.Fatalf("shared display name = %q, want Shared A", shared.Manifest.DisplayName)
	}
	kept, ok := station.NewStore().Get("reconcile-swap-a")
	if !ok || kept != swappedA {
		t.Fatal("the station that lost the shared id did not keep running")
	}
	if _, ok := station.NewStore().Get("reconcile-swap-b"); ok {
		t.Fatal("the station that took the shared id left its old id behind")
	}
}

// TestReconcileStationsMovesIDsAlongAChain moves stations onto the next id when
// that id's owner is also leaving, and refuses the move when the last id stays.
func TestReconcileStationsMovesIDsAlongAChain(t *testing.T) {
	root := t.TempDir()
	alpha := writeManifest(t, filepath.Join(root, "alpha"), "alpha.goradio.yml", "reconcile-chain-a", "A")
	beta := writeManifest(t, filepath.Join(root, "beta"), "beta.goradio.yml", "reconcile-chain-b", "B")
	gamma := writeManifest(t, filepath.Join(root, "gamma"), "gamma.goradio.yml", "reconcile-chain-c", "C")
	if err := station.DiscoverStations(root); err != nil {
		t.Fatalf("discover stations: %v", err)
	}
	stopStation(t, "reconcile-chain-a")
	stopStation(t, "reconcile-chain-b")
	stopStation(t, "reconcile-chain-c")
	stopStation(t, "reconcile-chain-d")
	stationA, ok := station.NewStore().Get("reconcile-chain-a")
	if !ok {
		t.Fatal("station A was not registered")
	}
	stationB, ok := station.NewStore().Get("reconcile-chain-b")
	if !ok {
		t.Fatal("station B was not registered")
	}
	stationC, ok := station.NewStore().Get("reconcile-chain-c")
	if !ok {
		t.Fatal("station C was not registered")
	}

	// C keeps its id, so B cannot take it and A cannot take B's id.
	if err := os.WriteFile(alpha, manifestYAML("reconcile-chain-b", "A to B"), 0o600); err != nil {
		t.Fatalf("rewrite A: %v", err)
	}
	if err := os.WriteFile(beta, manifestYAML("reconcile-chain-c", "B to C"), 0o600); err != nil {
		t.Fatalf("rewrite B: %v", err)
	}
	station.ReconcileStations(root)
	if got, ok := station.NewStore().Get("reconcile-chain-a"); !ok || got != stationA {
		t.Fatal("blocked chain restarted A")
	}
	if got, ok := station.NewStore().Get("reconcile-chain-b"); !ok || got != stationB {
		t.Fatal("blocked chain restarted B")
	}
	if got, ok := station.NewStore().Get("reconcile-chain-c"); !ok || got != stationC {
		t.Fatal("blocked chain restarted C")
	}

	if err := os.WriteFile(alpha, manifestYAML("reconcile-chain-b", "A moved"), 0o600); err != nil {
		t.Fatalf("rewrite A for the open chain: %v", err)
	}
	if err := os.WriteFile(beta, manifestYAML("reconcile-chain-d", "B moved"), 0o600); err != nil {
		t.Fatalf("rewrite B for the open chain: %v", err)
	}
	if err := os.WriteFile(gamma, manifestYAML("reconcile-chain-c", "C"), 0o600); err != nil {
		t.Fatalf("rewrite C: %v", err)
	}
	station.ReconcileStations(root)
	if _, ok := station.NewStore().Get("reconcile-chain-a"); ok {
		t.Fatal("A stayed on its old id after moving")
	}
	movedA, ok := station.NewStore().Get("reconcile-chain-b")
	if !ok || movedA == stationA || movedA.Manifest.DisplayName != "A moved" {
		t.Fatal("A did not take B's id")
	}
	movedB, ok := station.NewStore().Get("reconcile-chain-d")
	if !ok || movedB.Manifest.DisplayName != "B moved" {
		t.Fatal("B did not take the free id")
	}
	if got, ok := station.NewStore().Get("reconcile-chain-c"); !ok || got != stationC {
		t.Fatal("C restarted even though its file still uses the same id")
	}
}

// TestReconcileStationsRetargetsSymlinks follows a new directory target and
// drops a station whose outside directory disappeared.
func TestReconcileStationsRetargetsSymlinks(t *testing.T) {
	root := t.TempDir()
	first := t.TempDir()
	second := t.TempDir()
	third := t.TempDir()
	writeManifest(t, first, "station.goradio.yml", "reconcile-retarget-a", "First")
	writeManifest(t, second, "station.goradio.yml", "reconcile-retarget-b", "Second")
	keptPath := writeManifest(t, third, "station.goradio.yml", "reconcile-retarget-kept", "Kept")
	link := filepath.Join(root, "active")
	if err := os.Symlink(first, link); err != nil {
		t.Fatalf("symlink first station: %v", err)
	}
	keptLink := filepath.Join(root, "kept")
	if err := os.Symlink(third, keptLink); err != nil {
		t.Fatalf("symlink kept station: %v", err)
	}
	if err := os.Symlink(filepath.Join(root, "missing-target"), filepath.Join(root, "dangling")); err != nil {
		t.Fatalf("dangling directory symlink: %v", err)
	}
	if err := os.Symlink(filepath.Join(root, "missing-file"), filepath.Join(root, "dangling.goradio.yml")); err != nil {
		t.Fatalf("dangling manifest symlink: %v", err)
	}
	station.ReconcileStations(root)
	stopStation(t, "reconcile-retarget-a")
	stopStation(t, "reconcile-retarget-b")
	stopStation(t, "reconcile-retarget-kept")
	if _, ok := station.NewStore().Get("reconcile-retarget-a"); !ok {
		t.Fatal("first symlink target was not registered")
	}
	kept, ok := station.NewStore().Get("reconcile-retarget-kept")
	if !ok {
		t.Fatal("second symlink target was not registered")
	}

	if err := os.Remove(link); err != nil {
		t.Fatalf("remove active symlink: %v", err)
	}
	if err := os.Symlink(second, link); err != nil {
		t.Fatalf("retarget symlink: %v", err)
	}
	station.ReconcileStations(root)
	if _, ok := station.NewStore().Get("reconcile-retarget-a"); ok {
		t.Fatal("old symlink target stayed registered")
	}
	retargeted, ok := station.NewStore().Get("reconcile-retarget-b")
	if !ok || retargeted.Manifest.DisplayName != "Second" {
		t.Fatal("new symlink target was not registered")
	}
	if got, ok := station.NewStore().Get("reconcile-retarget-kept"); !ok || got != kept {
		t.Fatal("retargeting one symlink restarted the other station")
	}

	if err := os.RemoveAll(third); err != nil {
		t.Fatalf("remove kept target: %v", err)
	}
	station.ReconcileStations(root)
	if _, ok := station.NewStore().Get("reconcile-retarget-kept"); ok {
		t.Fatal("station stayed registered after its directory was deleted")
	}
	if _, ok := station.NewStore().Get("reconcile-retarget-b"); !ok {
		t.Fatal("unrelated symlink target was removed")
	}
	if _, err := os.Stat(keptPath); !os.IsNotExist(err) {
		t.Fatalf("deleted target stat = %v, want not exist", err)
	}
}

// TestReconcileStationsFollowsRelativeSymlink resolves a relative directory link.
func TestReconcileStationsFollowsRelativeSymlink(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "stations")
	outside := filepath.Join(parent, "outside")
	writeManifest(t, outside, "station.goradio.yml", "reconcile-rel-link", "Relative")
	if err := os.Mkdir(root, 0o755); err != nil {
		t.Fatalf("create stations root: %v", err)
	}
	if err := os.Symlink("../outside", filepath.Join(root, "linked")); err != nil {
		t.Fatalf("relative symlink: %v", err)
	}
	if err := station.DiscoverStations(root); err != nil {
		t.Fatalf("discover stations: %v", err)
	}
	stopStation(t, "reconcile-rel-link")
	loaded, ok := station.NewStore().Get("reconcile-rel-link")
	if !ok {
		t.Fatal("relative symlink was not registered")
	}
	if loaded.Manifest.DisplayName != "Relative" {
		t.Fatalf("display name = %q, want Relative", loaded.Manifest.DisplayName)
	}
}

// TestReconcileStationsKeepsStationWhenIDIsCleared ignores a manifest that no
// longer has an id.
func TestReconcileStationsKeepsStationWhenIDIsCleared(t *testing.T) {
	root := t.TempDir()
	path := writeManifest(t, filepath.Join(root, "alpha"), "alpha.goradio.yml", "reconcile-blank-id", "Named")
	if err := station.DiscoverStations(root); err != nil {
		t.Fatalf("discover stations: %v", err)
	}
	stopStation(t, "reconcile-blank-id")
	running, ok := station.NewStore().Get("reconcile-blank-id")
	if !ok {
		t.Fatal("station was not registered")
	}
	blank := []byte(`id: ""
display_name: Blank
root_data_dir: .
artwork: {}
audio_stream: {}
`)
	if err := os.WriteFile(path, blank, 0o600); err != nil {
		t.Fatalf("clear id: %v", err)
	}
	station.ReconcileStations(root)
	if got, ok := station.NewStore().Get("reconcile-blank-id"); !ok || got != running {
		t.Fatal("blank id replaced the running station")
	}
	if running.Manifest.DisplayName != "Named" {
		t.Fatalf("display name = %q, want Named", running.Manifest.DisplayName)
	}
}
