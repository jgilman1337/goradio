package station

import (
	"path/filepath"
	"strings"
	"sync"
)

const (
	// manifestNoticeNone means the last scan of this file did not record a problem.
	manifestNoticeNone uint8 = iota
	// manifestNoticeRead means the file could not be read.
	manifestNoticeRead
	// manifestNoticeLoad means the file was read but is not a valid manifest.
	manifestNoticeLoad
	// manifestNoticeDuplicate means another manifest already registered this id.
	manifestNoticeDuplicate
	// manifestNoticeCollision means an edited manifest changed its id to one
	// that another running station already uses.
	manifestNoticeCollision
)

// manifestBinding is the last scan result for one manifest path.
type manifestBinding struct {
	// id is the station id this path registered, or the id it tried to register.
	id string
	// sum is the file hash last applied to a running station. A duplicate path
	// stores the hash that was skipped.
	sum [32]byte
	// active is true when this path owns the running station with id.
	active bool
	// notice is the last problem recorded for this path.
	notice uint8
	// noticeSum is the file hash that produced notice. A repeated scan of the
	// same bytes does not log the problem again and does not load the manifest
	// again. A referenced file changing is not a new hash.
	noticeSum [32]byte
}

// manifestIndex remembers which manifest file produced which station so a
// later scan can add, replace, and remove stations.
type manifestIndex struct {
	// mu guards the index fields.
	mu sync.Mutex
	// byPath is keyed by the manifest file path.
	byPath map[string]manifestBinding
	// roots maps a configured stations path to the real directory last scanned.
	// Those differ when the configured path is a symlink.
	roots map[string]string
	// linked maps a configured stations path to real directories outside the
	// root that were reached through a directory symlink on the last scan.
	linked map[string][]string
	// reportedMissing suppresses a repeated log when stations root is gone.
	reportedMissing bool
}

var (
	// manifestIndexOnce initializes the process-wide manifest index once.
	manifestIndexOnce sync.Once
	// manifestIndexInst is the singleton index shared by discovery and the watcher.
	manifestIndexInst *manifestIndex
)

// stationManifests returns the process-wide manifest index.
func stationManifests() *manifestIndex {
	// Build the empty index on first use so tests and main share it.
	manifestIndexOnce.Do(func() {
		manifestIndexInst = &manifestIndex{
			byPath: make(map[string]manifestBinding),
			roots:  make(map[string]string),
			linked: make(map[string][]string),
		}
	})
	return manifestIndexInst
}

// idClaimedByOther reports whether a path other than owner has an active
// binding for id. A scan that moves several stations updates bindings as it
// goes, so the previous id may already belong to a station that was started
// earlier in the same scan.
func (m *manifestIndex) idClaimedByOther(id, owner string) bool {
	for path, binding := range m.byPath {
		if path != owner && binding.active && binding.id == id {
			return true
		}
	}
	return false
}

// get returns the binding for path.
func (m *manifestIndex) get(path string) (manifestBinding, bool) {
	binding, ok := m.byPath[path]
	return binding, ok
}

// put stores binding for path.
func (m *manifestIndex) put(path string, binding manifestBinding) {
	// The index is created with a map; a nil map would mean the singleton was bypassed.
	if m.byPath == nil {
		m.byPath = make(map[string]manifestBinding)
	}
	m.byPath[path] = binding
}

// delete removes path from the index.
func (m *manifestIndex) delete(path string) {
	delete(m.byPath, path)
}

// hasUnder reports whether a manifest file is recorded inside root.
func (m *manifestIndex) hasUnder(root string) bool {
	for path := range m.byPath {
		// The directory itself is not a manifest file.
		if path != root && pathUnderRoot(root, path) {
			return true
		}
	}
	return false
}

// under returns bindings whose files live in root.
func (m *manifestIndex) under(root string) map[string]manifestBinding {
	owned := make(map[string]manifestBinding)
	for path, binding := range m.byPath {
		// Ignore manifests discovered under a different root.
		if !pathUnderRoot(root, path) {
			continue
		}
		owned[path] = binding
	}
	return owned
}

// forgetRoot drops stations loaded from configured, including a resolved
// symlink target and directories that were only reached through a symlink.
func (m *manifestIndex) forgetRoot(configured string) {
	scanned := configured
	// The last successful scan may have walked the symlink target, not the link path.
	if resolved, ok := m.roots[configured]; ok && resolved != "" {
		scanned = resolved
	}
	removeAbsentManifests(scanned, nil, nil)
	for _, extra := range m.linked[configured] {
		// scanned was already cleared. A linked directory is a second tree.
		if extra == scanned {
			continue
		}
		removeAbsentManifests(extra, nil, nil)
	}
	delete(m.roots, configured)
	delete(m.linked, configured)
}

// followSymlinkDir reports whether a directory symlink should be walked.
// Links to the stations root, to somewhere already being walked, or to an
// ancestor of the root are skipped so a loop cannot rescan the tree.
func followSymlinkDir(root, target string, walking map[string]struct{}) bool {
	target = filepath.Clean(target)
	// This directory is already on the current walk.
	if _, ok := walking[target]; ok {
		return false
	}
	// The real directory inside the root is visited under its own name.
	if target == root || pathUnderRoot(root, target) {
		return false
	}
	// An ancestor contains this root. Walking it would load every sibling too.
	if pathUnderRoot(target, root) {
		return false
	}
	return true
}

// pathUnderAny reports whether path is inside any root.
func pathUnderAny(path string, roots []string) bool {
	for _, root := range roots {
		// A blocked directory covers the manifest files recorded beneath it.
		if pathUnderRoot(root, path) {
			return true
		}
	}
	return false
}

// pathUnderRoot reports whether path is root or a file inside root.
func pathUnderRoot(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	// A path that cannot be made relative to root is not part of this scan.
	if err != nil {
		return false
	}
	// Walk can record the root itself. Parent-relative results belong elsewhere.
	if rel == "." {
		return true
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
