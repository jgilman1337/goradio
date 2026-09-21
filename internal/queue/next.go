package queue

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	iopkg "github.com/jgilman1337/goradio/pkg/io"
	"github.com/jgilman1337/goradio/pkg/ringbuffer"
)

// EmptyLibraryRetry is how long LoadNext waits before retrying after an empty
// or undersized library error.
const EmptyLibraryRetry = 10 * time.Second

// FillNextQueue loads songs until the next-song queue is full.
func (q *Queue) FillNextQueue() error {
	// Load songs until the next-song queue is full.
	for !q.NextSongs.IsFull() {
		if err := q.LoadNext(); err != nil {
			return err
		}
	}

	return nil
}

// LoadNext scans the library, drops queued paths that vanished, then enqueues
// a song that is not on the playhead or already in the next queue.
func (q *Queue) LoadNext() error {
	songs, err := q.scanSongPaths()
	if err != nil {
		return err
	}

	// Drop files that were deleted since the last scan before picking.
	q.dropMissingSongs(libraryPathSet(songs))

	// Pick a song from the list of songs.
	path, err := q.PickSongPath(songs)
	if err != nil {
		return err
	}

	// Resolve the song metadata.
	song, err := resolveSong(path, q.artwork, q.alwaysFallback)
	if err != nil {
		return fmt.Errorf("station: resolve song %q: %w", path, err)
	}

	// Enqueue through EnqueueNext so station fallback art and metadata
	// defaults are stamped on the song if Analyze found none.
	if err := q.EnqueueNext(song); err != nil {
		return fmt.Errorf("station: enqueue song %q: %w", path, err)
	}

	return nil
}

// ReconcileLibrary scans the data directory, removes queued songs whose files
// are gone, and errors when the live library cannot fill the playhead and next
// queue without repeats.
func (q *Queue) ReconcileLibrary() (dropped bool, err error) {
	songs, err := q.scanSongPaths()
	if err != nil {
		return false, err
	}
	dropped = q.dropMissingSongs(libraryPathSet(songs))
	return dropped, q.checkLibrarySize(songs)
}

// reportSongCount publishes the number of playable files found by a scan.
func (q *Queue) reportSongCount(count int) {
	if q == nil || q.onSongCountChange == nil {
		return
	}
	q.onSongCountChange(count)
}

// PickSongPath selects the next song path from songs without resolving metadata.
// It refuses any path already on the playhead or in the next queue. A library
// smaller than one playhead slot plus the next-queue length is an error.
func (q *Queue) PickSongPath(songs []string) (string, error) {
	if err := q.checkLibrarySize(songs); err != nil {
		return "", err
	}

	// Never choose the playing song or anything already queued to play.
	candidates := filterExcludedPaths(songs, q.excludedPickPaths())
	if len(candidates) == 0 {
		return "", fmt.Errorf("%w: every library path is on the playhead or in the next queue", ErrTooFewSongs)
	}

	// Pick a random song from the remaining files.
	index, err := randomIndex(len(candidates))
	if err != nil {
		return "", err
	}

	return candidates[index], nil
}

// excludedPickPaths returns playhead and next-queue paths that must not be chosen.
func (q *Queue) excludedPickPaths() map[string]bool {
	q.mu.RLock()
	defer q.mu.RUnlock()

	excluded := make(map[string]bool)

	// Repeating the playhead song would air the same file back-to-back.
	if path := songPath(q.CurrentSong); path != "" {
		excluded[path] = true
	}

	// Upcoming slots already hold these paths.
	for song := range q.NextSongs.All() {
		if path := songPath(song); path != "" {
			excluded[path] = true
		}
	}

	return excluded
}

// dropMissingSongs removes next and previous entries whose files are not in live.
func (q *Queue) dropMissingSongs(live map[string]bool) bool {
	if q.isAudioFile == nil {
		// Tests that enqueue synthetic paths never scan a real library.
		return false
	}

	q.mu.Lock()
	defer q.mu.Unlock()

	nextDropped := keepLiveSongs(q.NextSongs, live)
	prevDropped := keepLiveSongs(q.PrevSongs, live)
	return nextDropped || prevDropped
}

// keepLiveSongs rewrites buf to songs whose paths still exist in live.
func keepLiveSongs(buf *ringbuffer.RingBuffer[*Song], live map[string]bool) bool {
	if buf == nil {
		return false
	}

	missing := false
	for song := range buf.All() {
		path := songPath(song)
		if path != "" && !live[path] {
			missing = true
			break
		}
	}
	if !missing {
		return false
	}

	kept := make([]*Song, 0, buf.Length())
	for {
		song, err := buf.TryReadOne()
		if err != nil {
			break
		}
		if song == nil {
			continue
		}
		path := songPath(song)
		if path != "" && !live[path] {
			continue
		}
		kept = append(kept, song)
	}
	for _, song := range kept {
		if err := buf.TryWriteOne(song); err != nil {
			return true
		}
	}
	return true
}

// scanSongPaths walks the station data directory for playable audio files.
func (q *Queue) scanSongPaths() ([]string, error) {
	// Two workers share this scan. Do not walk or warn again until the
	// empty-library retry elapses.
	if q.skipEmptyRescan() {
		return nil, ErrNoSongs
	}

	songs, err := iopkg.WalkRecursive(q.songDir, func(path string) bool {
		if q.isAudioFile == nil {
			// Tests that never set IsAudioFile have no playable files.
			return false
		}
		return q.isAudioFile(filepath.Ext(path))
	})
	if err != nil {
		// A missing data directory is an empty library, not a walk bug.
		if errors.Is(err, os.ErrNotExist) {
			q.reportSongCount(0)
			q.logLibraryScan(0, true)
			return nil, ErrNoSongs
		}
		return nil, fmt.Errorf("station: walk songs: %w", err)
	}
	q.reportSongCount(len(songs))
	q.logLibraryScan(len(songs), false)
	return songs, nil
}

// skipEmptyRescan is true when a recent walk already found no songs.
func (q *Queue) skipEmptyRescan() bool {
	if q == nil {
		return false
	}
	ns := q.lastEmptyScan.Load()
	// Zero means songs were found or no empty scan has run yet.
	if ns == 0 {
		return false
	}
	return time.Since(time.Unix(0, ns)) < EmptyLibraryRetry
}

// logLibraryScan records a library walk. Empty results warn at most once per
// EmptyLibraryRetry. The station logger already includes station id.
func (q *Queue) logLibraryScan(count int, missingDir bool) {
	if q == nil {
		return
	}
	if count == 0 {
		q.lastEmptyScan.Store(time.Now().UnixNano())
	} else {
		q.lastEmptyScan.Store(0)
	}
	if q.logger == nil {
		return
	}
	args := []any{"dir", q.songDir, "songs", count}
	// Distinguish a missing folder from a folder that has no audio files.
	if missingDir {
		args = append(args, "reason", "directory does not exist")
	}
	if count == 0 {
		q.logger.Warn("library scan found no songs", args...)
		return
	}
	q.logger.Debug("library scan", args...)
}

// checkLibrarySize errors when unique files cannot fill the playhead and next queue.
func (q *Queue) checkLibrarySize(songs []string) error {
	have := uniquePathCount(songs)
	if have == 0 {
		return ErrNoSongs
	}
	need := RequiredLibrarySize(q.nextQueueSize)
	if have < need {
		return fmt.Errorf("%w: have %d unique, need %d (1 playhead + next queue of %d)", ErrTooFewSongs, have, need, q.nextQueueSize)
	}
	return nil
}

// libraryPathSet is a set of filesystem paths from a library scan.
func libraryPathSet(songs []string) map[string]bool {
	live := make(map[string]bool, len(songs))
	for _, path := range songs {
		if path == "" {
			continue
		}
		live[path] = true
	}
	return live
}

// uniquePathCount is the number of distinct filesystem paths in songs.
func uniquePathCount(songs []string) int {
	return len(libraryPathSet(songs))
}

// filterExcludedPaths keeps library paths that are not in excluded.
func filterExcludedPaths(songs []string, excluded map[string]bool) []string {
	if len(songs) == 0 {
		return nil
	}
	filtered := make([]string, 0, len(songs))
	for _, path := range songs {
		if excluded[path] {
			continue
		}
		filtered = append(filtered, path)
	}
	return filtered
}
