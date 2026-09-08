package queue

import (
	"fmt"
	"path/filepath"

	iopkg "github.com/jgilman1337/goradio/pkg/io"
)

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

// LoadNext picks a song from the station data directory, resolves its metadata,
// and enqueues it in the next-song buffer.
func (q *Queue) LoadNext() error {
	// Walk the station data directory recursively and return compatible audio file paths.
	songs, err := iopkg.WalkRecursive(q.songDir, func(path string) bool {
		if q.isAudioFile == nil {
			return false
		}
		return q.isAudioFile(filepath.Ext(path))
	})
	if err != nil {
		return fmt.Errorf("station: walk songs: %w", err)
	}

	// If there are no songs, return an error.
	if len(songs) == 0 {
		return ErrNoSongs
	}

	// Pick a song from the list of songs.
	path, err := q.PickSongPath(songs)
	if err != nil {
		return err
	}

	// Resolve the song metadata.
	song, err := resolveSong(path, q.artwork)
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

// PickSongPath selects the next song path from songs without resolving metadata.
func (q *Queue) PickSongPath(songs []string) (string, error) {
	// If the recent song ratio is not met, exclude recent songs.
	candidates := songs
	if ShouldExcludeRecent(len(songs), q.prevQueueSize, q.nextQueueSize) {
		// Get the recent song paths.
		excluded := q.recentSongPaths()

		// Filter the songs to exclude recent songs.
		filtered := make([]string, 0, len(songs))
		for _, path := range songs {
			if !excluded[path] {
				filtered = append(filtered, path)
			}
		}

		// If there are any remaining songs, use them as candidates.
		if len(filtered) > 0 {
			candidates = filtered
		}
	}

	// Pick a random song from the candidates.
	index, err := randomIndex(len(candidates))
	if err != nil {
		return "", err
	}

	return candidates[index], nil
}

// recentSongPaths returns the current, next, and previous song paths so
// PickSongPath can avoid repeating them when the library is large enough.
func (q *Queue) recentSongPaths() map[string]bool {
	q.mu.RLock()
	defer q.mu.RUnlock()

	// Create a map to store the recent song paths.
	recent := make(map[string]bool)

	// Add the current song to the map.
	if path := songPath(q.CurrentSong); path != "" {
		recent[path] = true
	}

	// Add the next songs to the map.
	for song := range q.NextSongs.All() {
		if path := songPath(song); path != "" {
			recent[path] = true
		}
	}

	// Add the previous songs to the map.
	for song := range q.PrevSongs.All() {
		if path := songPath(song); path != "" {
			recent[path] = true
		}
	}

	return recent
}
