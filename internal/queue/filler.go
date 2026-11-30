package queue

import (
	"fmt"
)

// AcceptsPlugin reports whether a plugin song can be placed in the next queue.
// A next queue that holds only library filler can be replaced, so it still
// accepts a plugin song when the ring is full of that filler.
func (q *Queue) AcceptsPlugin() bool {
	if q == nil || q.NextSongs == nil {
		return false
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.nextOnlyFillerLocked() {
		return true
	}
	return !q.NextSongs.IsFull()
}

// EnqueuePlugin appends a plugin song. Library filler still sitting in the
// next queue is dropped so the downloaded item plays next.
func (q *Queue) EnqueuePlugin(song *Song) error {
	if q == nil || song == nil {
		return fmt.Errorf("station: nil plugin song")
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.nextOnlyFillerLocked() {
		q.drainNextLocked()
	}
	if q.NextSongs.IsFull() {
		return fmt.Errorf("station: next queue is full")
	}
	q.finalizeSong(song)
	if err := q.NextSongs.TryWriteOne(song); err != nil {
		return fmt.Errorf("station: enqueue plugin song: %w", err)
	}
	return nil
}

// LoadFiller enqueues one library song. It does not require the library to
// be large enough to fill the whole next queue, because filler is only a
// stand-in until a plugin item is ready.
func (q *Queue) LoadFiller() error {
	songs, err := q.scanSongPaths()
	if err != nil {
		return err
	}
	if len(songs) == 0 {
		return ErrNoSongs
	}
	candidates := filterExcludedPaths(songs, q.excludedPickPaths())
	if len(candidates) == 0 {
		return ErrNoSongs
	}
	index, err := randomIndex(len(candidates))
	if err != nil {
		return err
	}
	path := candidates[index]
	song, err := resolveSong(path, q.artwork, q.alwaysFallback)
	if err != nil {
		return fmt.Errorf("station: resolve song %q: %w", path, err)
	}
	if err := q.EnqueueNext(song); err != nil {
		return fmt.Errorf("station: enqueue song %q: %w", path, err)
	}
	return nil
}

// nextOnlyFillerLocked reports whether every upcoming song is library audio.
// The caller must hold q.mu. An empty queue is not filler.
func (q *Queue) nextOnlyFillerLocked() bool {
	if q.NextSongs == nil || q.NextSongs.IsEmpty() {
		return false
	}
	only := true
	// All holds the ring lock for the whole iteration, so this loop must not
	// write the ring.
	for song := range q.NextSongs.All() {
		if song != nil && song.Plugin {
			only = false
			break
		}
	}
	return only
}

// drainNextLocked removes every upcoming song. The caller must hold q.mu.
func (q *Queue) drainNextLocked() {
	if q.NextSongs == nil {
		return
	}
	for {
		if _, err := q.NextSongs.TryReadOne(); err != nil {
			return
		}
	}
}
