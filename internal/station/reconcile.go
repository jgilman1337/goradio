package station

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/jgilman1337/goradio/internal/logger"
	"github.com/jgilman1337/goradio/internal/plugin"
)

// isStationManifest reports whether name is a goradio station manifest file.
func isStationManifest(name string) bool {
	base := strings.ToLower(filepath.Base(name))
	return strings.HasSuffix(base, "goradio.yaml") || strings.HasSuffix(base, "goradio.yml")
}

// syncStations matches the station store to manifest files under rootDir.
// strict is true for process startup: the first unreadable or invalid manifest
// aborts the scan. A lenient scan logs that failure and keeps going, and a
// manifest that was already running is left in place until a later scan loads.
func syncStations(rootDir string, strict bool) error {
	rootDir = filepath.Clean(rootDir)
	// configured is the path the caller passed. The walk may use a different
	// path after a symlink is resolved.
	configured := rootDir
	index := stationManifests()
	log := logger.Get()

	// Hold the index for the whole scan so two reconciles cannot retire the
	// same station or start two copies of one manifest.
	index.mu.Lock()
	defer index.mu.Unlock()

	info, err := os.Stat(rootDir)
	// A missing tree at startup is fatal. Later scans treat it as every
	// manifest having been deleted.
	if err != nil {
		if os.IsNotExist(err) && !strict {
			index.forgetRoot(configured)
			if !index.reportedMissing {
				log.Error("stations root is missing", "root", rootDir)
				index.reportedMissing = true
			}
			return nil
		}
		if !strict {
			log.Error("unable to read stations root", "root", rootDir, "error", err)
			return nil
		}
		return err
	}
	// A file in place of the stations directory cannot contain manifests.
	// Startup fails closed. A later scan drops stations that were loaded
	// from this path while it was still a directory.
	if !info.IsDir() {
		err := fmt.Errorf("station: stations root %q is not a directory", rootDir)
		if !strict {
			index.forgetRoot(configured)
			if !index.reportedMissing {
				log.Error("unable to read stations root", "root", rootDir, "error", err)
				index.reportedMissing = true
			}
			return nil
		}
		return err
	}
	// Resolve a symlinked stations root so the walk lists the target. filepath.Walk
	// uses Lstat and would otherwise treat the link itself as a non-directory.
	resolved, err := filepath.EvalSymlinks(rootDir)
	if err != nil {
		if !strict {
			log.Error("unable to read stations root", "root", configured, "error", err)
			return nil
		}
		return err
	}
	rootDir = resolved
	index.reportedMissing = false

	// seen lists manifest paths that still exist, including ones that fail to load.
	seen := make(map[string]struct{})
	// found is those paths in walk order so the first duplicate id wins.
	var found []string
	// blocked lists unreadable directories that already contain a manifest.
	// Files under them stay registered. Deletes outside them still apply.
	var blocked []string
	// linked lists real directories outside the root reached through a symlink.
	var linked []string
	// walking records real directories already entered, so a symlink loop stops.
	walking := map[string]struct{}{rootDir: {}}
	var walkDir func(string) error
	walkDir = func(dir string) error {
		return filepath.Walk(dir, func(path string, fileInfo os.FileInfo, walkErr error) error {
			// A mode-600 album inside a station data dir must not abort discovery
			// or Docker will restart the process in a tight loop.
			if walkErr != nil {
				if os.IsPermission(walkErr) {
					// An unreadable album must not hide manifest deletes elsewhere.
					// A directory that already holds a manifest cannot be listed,
					// so that manifest is kept until the directory is readable again.
					if fileInfo != nil && fileInfo.IsDir() {
						if index.hasUnder(path) {
							blocked = append(blocked, path)
						}
						return filepath.SkipDir
					}
					return nil
				}
				return walkErr
			}

			// A directory symlink is not a manifest. Follow it when it points
			// at a station folder outside this root.
			if fileInfo != nil && fileInfo.Mode()&os.ModeSymlink != 0 {
				target, evalErr := filepath.EvalSymlinks(path)
				if evalErr == nil {
					stat, statErr := os.Stat(target)
					if statErr == nil && stat.IsDir() {
						if followSymlinkDir(rootDir, target, walking) {
							walking[target] = struct{}{}
							linked = append(linked, target)
							if err := walkDir(target); err != nil {
								return err
							}
						}
						return nil
					}
				}
			}

			// Directories are walked; they are not manifests.
			if fileInfo == nil || fileInfo.IsDir() {
				return nil
			}

			// The station root may contain unrelated YAML, such as vendored project metadata.
			if !isStationManifest(path) {
				return nil
			}

			seen[path] = struct{}{}
			found = append(found, path)
			return nil
		})
	}
	walkErr := walkDir(rootDir)
	// A failed listing must not delete stations whose directories were never visited.
	if walkErr != nil {
		if strict {
			return walkErr
		}
		log.Error("station manifest scan failed", "root", rootDir, "error", walkErr)
	} else {
		// Drop deleted manifests before loading new ones so a renamed file does not
		// lose to the station it just replaced, and a skipped duplicate can take
		// over when the winning file disappears.
		removeAbsentManifests(rootDir, seen, blocked)
		for _, extra := range index.linked[configured] {
			// Stations reached through a symlink live outside the root path.
			if extra != rootDir {
				removeAbsentManifests(extra, seen, blocked)
			}
		}
		index.roots[configured] = rootDir
		index.linked[configured] = append([]string(nil), linked...)
	}
	// Let files exchange ids before each file is applied. A rename that another
	// running file still owns stays put inside applyManifestFile.
	releaseRelocatedStations(found)
	for _, path := range found {
		applyErr := applyManifestFile(path)
		// Startup still fails closed. A running server keeps the previous station.
		if applyErr != nil {
			if strict {
				return applyErr
			}
			log.Error("station manifest not applied", "path", path, "error", applyErr)
		}
	}
	return nil
}

// stationMove is one running manifest whose file now asks for a different id.
type stationMove struct {
	// oldID is the id the running station was registered under.
	oldID string
	// newID is the id in the manifest file on this scan.
	newID string
}

// releaseRelocatedStations stops stations that are trading ids, or moving onto
// an id nobody will still be using. A file that wants an id another file is
// keeping is left alone so applyManifestFile can reject the collision.
func releaseRelocatedStations(paths []string) {
	index := stationManifests()
	// owners maps a running station id to the manifest path that started it.
	owners := make(map[string]string)
	for path, binding := range index.byPath {
		if binding.active && binding.id != "" {
			owners[binding.id] = path
		}
	}

	var moves []stationMove
	// wanted counts how many files on this scan ask for each id.
	wanted := make(map[string]int)
	for _, path := range paths {
		nextID, ok := relocatingID(path)
		if !ok {
			continue
		}
		binding, _ := index.get(path)
		moves = append(moves, stationMove{oldID: binding.id, newID: nextID})
		wanted[nextID]++
	}
	if len(moves) == 0 {
		return
	}

	// movingFrom maps the id a station is leaving to the id its file now wants.
	movingFrom := make(map[string]string, len(moves))
	for _, move := range moves {
		movingFrom[move.oldID] = move.newID
	}
	released := make(map[string]bool)
	var canRelease func(string, map[string]struct{}) bool
	canRelease = func(id string, stack map[string]struct{}) bool {
		if released[id] {
			return true
		}
		// Two files asking for one id are not a clean exchange.
		if wanted[id] > 1 {
			return false
		}
		_, owned := owners[id]
		// An id with no running station is free to claim.
		if !owned {
			released[id] = true
			return true
		}
		// A cycle of files that each take the id another is leaving can all move.
		if _, looping := stack[id]; looping {
			released[id] = true
			return true
		}
		nextID, moving := movingFrom[id]
		// The station that holds id is not leaving, or its file did not parse.
		if !moving || nextID == id {
			return false
		}
		stack[id] = struct{}{}
		if !canRelease(nextID, stack) {
			delete(stack, id)
			return false
		}
		delete(stack, id)
		released[id] = true
		return true
	}
	for _, move := range moves {
		canRelease(move.oldID, map[string]struct{}{})
	}
	for _, move := range moves {
		// Stop a station only when both the id it holds and the id it wants are free.
		if released[move.oldID] && released[move.newID] {
			stopStoredStation(move.oldID)
		}
	}
}

// relocatingID returns the id in path when that file parses and names a
// different id than the running station for path.
func relocatingID(path string) (string, bool) {
	index := stationManifests()
	binding, known := index.get(path)
	// A path that never started a station is not leaving an id.
	if !known || !binding.active || binding.id == "" {
		return "", false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", false
	}
	// Identical bytes are not changing the id.
	if sha256.Sum256(data) == binding.sum {
		return "", false
	}
	manifest, err := parseManifestYAML(path, data)
	if err != nil {
		return "", false
	}
	if err := plugin.Validate(manifest.PluginsDir, manifest.Plugins); err != nil {
		return "", false
	}
	if manifest.ID == binding.id {
		return "", false
	}
	return manifest.ID, true
}

// applyManifestFile loads path and starts, restarts, or skips the station it describes.
// A nil error means the file was applied or an already-reported problem was ignored.
// An ignored problem stays ignored until the manifest bytes change. A referenced
// file, such as fallback artwork, appearing or changing does not by itself cause
// another load.
func applyManifestFile(path string) error {
	index := stationManifests()
	prev, known := index.get(path)

	data, err := os.ReadFile(path)
	// The same unreadable file should not be logged on every scan.
	if err != nil {
		if known && prev.notice == manifestNoticeRead {
			return nil
		}
		prev.notice = manifestNoticeRead
		index.put(path, prev)
		return fmt.Errorf("station: read manifest %q: %w", path, err)
	}

	sum := sha256.Sum256(data)
	// Identical bytes do not restart a station that is already running.
	if known && prev.active && prev.sum == sum {
		return nil
	}
	// An invalid file whose bytes have not changed is not loaded again. A station
	// already on air for this path keeps broadcasting. A referenced file
	// appearing later is not a change to this hash.
	if known && prev.notice == manifestNoticeLoad && prev.noticeSum == sum {
		return nil
	}
	// A duplicate that is still blocked does not need to be parsed again.
	if known && !prev.active && prev.notice == manifestNoticeDuplicate && prev.noticeSum == sum && NewStore().Has(prev.id) {
		return nil
	}

	manifest, err := parseManifestYAML(path, data)
	if err != nil {
		prev.notice = manifestNoticeLoad
		prev.noticeSum = sum
		index.put(path, prev)
		return fmt.Errorf("station: load manifest %q: %w", path, err)
	}

	// A bad plugin dial aborts the update the same way a bad manifest does,
	// so the process does not broadcast a station whose script cannot run.
	if err := plugin.Validate(manifest.PluginsDir, manifest.Plugins); err != nil {
		prev.notice = manifestNoticeLoad
		prev.noticeSum = sum
		index.put(path, prev)
		return fmt.Errorf("station: plugins for %q: %w", manifest.ID, err)
	}

	store := NewStore()
	log := logger.Get()
	reloaded := known && prev.active

	// An id rename must not steal a station that another file still owns.
	if reloaded && prev.id != manifest.ID && store.Has(manifest.ID) {
		if prev.notice != manifestNoticeCollision || prev.noticeSum != sum {
			log.Warn("skipping manifest id change", "id", manifest.ID, "previous_id", prev.id, "path", path)
		}
		prev.notice = manifestNoticeCollision
		prev.noticeSum = sum
		index.put(path, prev)
		return nil
	}

	// Replacing a station drops the old workers before the new ones start.
	// Another file in this scan may already have claimed the previous id.
	if reloaded && prev.id != manifest.ID && !index.idClaimedByOther(prev.id, path) {
		stopStoredStation(prev.id)
	}
	if existing, ok := store.Get(manifest.ID); ok {
		// Same path and id: restart so mounts, plugins, and library paths match the file.
		if reloaded && prev.id == manifest.ID {
			store.Remove(manifest.ID)
			existing.Stop()
		} else {
			if prev.notice != manifestNoticeDuplicate || prev.noticeSum != sum {
				log.Warn("skipping duplicate station ID", "id", manifest.ID, "path", path)
			}
			index.put(path, manifestBinding{
				id:        manifest.ID,
				sum:       sum,
				active:    false,
				notice:    manifestNoticeDuplicate,
				noticeSum: sum,
			})
			return nil
		}
	}

	started := NewStationBuilderFromManifest(manifest).WithLogger(log).Build()
	// Add before Start so a duplicate id cannot launch a second pair of workers.
	if !store.Add(started) {
		if prev.notice != manifestNoticeDuplicate || prev.noticeSum != sum {
			log.Warn("skipping duplicate station ID", "id", manifest.ID, "path", path)
		}
		index.put(path, manifestBinding{
			id:        manifest.ID,
			sum:       sum,
			active:    false,
			notice:    manifestNoticeDuplicate,
			noticeSum: sum,
		})
		return nil
	}
	index.put(path, manifestBinding{
		id:     started.ID,
		sum:    sum,
		active: true,
	})
	if reloaded && prev.id != manifest.ID {
		log.Info("reloaded station", "id", manifest.ID, "previous_id", prev.id, "path", path)
	} else if reloaded {
		log.Info("reloaded station", "id", manifest.ID, "path", path)
	} else {
		log.Info("added station", "id", manifest.ID, "path", path)
	}
	started.Start()
	return nil
}

// removeAbsentManifests stops stations whose manifest files are no longer under root.
// seen is the set of manifest paths that existed on this scan. A nil seen drops
// every binding under root. blocked directories could not be listed; manifests
// inside them are left alone.
func removeAbsentManifests(root string, seen map[string]struct{}, blocked []string) {
	index := stationManifests()
	log := logger.Get()
	for path, binding := range index.under(root) {
		// The file is still in the tree. A load failure is handled by applyManifestFile.
		if _, ok := seen[path]; ok {
			continue
		}
		// The parent directory could not be listed, so absence is not evidence
		// that this manifest was deleted.
		if pathUnderAny(path, blocked) {
			continue
		}
		// Only the path that started the station may stop it. A skipped duplicate
		// must not tear down the station that won the id.
		if binding.active && binding.id != "" {
			stopStoredStation(binding.id)
			log.Info("removed station", "id", binding.id, "path", path)
		}
		index.delete(path)
	}
}

// stopStoredStation removes id from the store and stops its workers.
func stopStoredStation(id string) {
	// An empty id is not a station. Callers use it for bindings that never started.
	if id == "" {
		return
	}
	store := NewStore()
	current, ok := store.Get(id)
	// The station may already have been removed by a rename in this same scan.
	if !ok {
		return
	}
	store.Remove(id)
	current.Stop()
}
