package queue

import (
	"errors"
	"fmt"

	argcv "github.com/argcv/ringbuffer"
	"github.com/jgilman1337/goradio/internal/player"
)

var (
	// ErrNoNextSong is returned when the next-song queue has no songs to play.
	ErrNoNextSong = errors.New("station: no next song available")
)

// AdvanceAtSongEnd promotes the already-queued next song after encode EOF.
// It does not wait on LoadNext; the filler replenishes the upcoming slot.
// It returns true when a new song was started.
func (q *Queue) AdvanceAtSongEnd(playhead *player.Playhead) (bool, error) {
	if !q.HasCurrentSong() {
		// Nothing finished; workers should keep waiting rather than Play.
		return false, nil
	}

	err := q.play(playhead, false)
	if err != nil {
		// ErrNoSongs or ErrTooFewSongs means the new current song started but
		// the next slot could not be refilled. Still treat that as an advance.
		if errors.Is(err, ErrNoSongs) || errors.Is(err, ErrTooFewSongs) {
			return true, err
		}
		return false, err
	}
	return true, nil
}

// MarkCurrentFailed records that the current song could not be encoded.
func (q *Queue) MarkCurrentFailed() *Song {
	if q == nil {
		return nil
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.CurrentSong != nil {
		// Flag the song so skip/advance logic can distinguish encode failure
		// from a normal end-of-track.
		q.CurrentSong.PlaybackFailed = true
	}
	return q.CurrentSong
}

// Play advances the queue to the next song and starts playback on playhead.
//
// The current song moves into the previous queue, the next song becomes
// current, a new song is loaded into the next queue, and playhead is rewound
// to the start of the new current song. Call this to start playback. Song-end
// rotation uses AdvanceAtSongEnd so Analyze does not stall the encoder.
func (q *Queue) Play(playhead *player.Playhead) error {
	return q.play(playhead, true)
}

// play promotes the next song to current and rewinds playhead.
// refill loads a replacement into the upcoming queue. Song-end advance
// skips refill so the encoder can open the already-queued next file
// without waiting on Analyze; runQueueFiller tops the slot up afterward.
func (q *Queue) play(playhead *player.Playhead, refill bool) error {
	// Commit the queue transition while holding q.mu, but do not hold it
	// while loading metadata for the replacement next song. LoadNext may
	// call excludedPickPaths, which takes q.mu.RLock.
	q.mu.Lock()
	next, err := q.NextSongs.TryReadOne()
	if err != nil {
		q.mu.Unlock()
		if errors.Is(err, argcv.ErrIsEmpty) {
			return ErrNoNextSong
		}
		return fmt.Errorf("station: dequeue next song: %w", err)
	}

	// Keep the song that just finished in history, with fallback art if needed.
	var retired *Song
	if q.CurrentSong != nil {
		retired = q.CurrentSong
		if err := q.EnqueuePrev(q.CurrentSong); err != nil {
			q.mu.Unlock()
			return fmt.Errorf("station: enqueue previous song: %w", err)
		}
		// Temp plugin audio must not stay addressable from the previous queue.
		if retired.Plugin {
			retired.Path = ""
		}
	}

	q.setCurrent(next)
	current := q.CurrentSong
	callback := q.onRetire
	// Rewind before the new song is visible. Otherwise the stream worker can
	// open it at the previous track's position on a skip or at EOF.
	if playhead != nil {
		playhead.Rewind(current.PlayableDuration())
	}
	q.mu.Unlock()

	if retired != nil && retired.Plugin && callback != nil {
		callback(retired)
	}
	if !refill || q.skipRefill {
		// Filler will LoadNext; return so the encoder can open this song now.
		return nil
	}

	// Refill upcoming after promoting next. This must happen outside q.mu
	// because LoadNext may inspect the queue under a read lock.
	if loadErr := q.LoadNext(); loadErr != nil {
		return fmt.Errorf("station: replenish next song: %w", loadErr)
	}

	return nil
}

// RetireCurrentToPrev moves the current song into previous history without
// starting a replacement. Used when the next queue is empty after a skip.
func (q *Queue) RetireCurrentToPrev() error {
	if q == nil {
		return nil
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.CurrentSong == nil {
		return nil
	}
	retired := q.CurrentSong
	if err := q.EnqueuePrev(q.CurrentSong); err != nil {
		return err
	}
	if retired.Plugin {
		retired.Path = ""
	}
	// Clear current so HasCurrentSong is false until Play or SetCurrent.
	q.CurrentSong = nil
	callback := q.onRetire
	// Unlock before the host deletes files. The callback may take its own locks.
	q.mu.Unlock()
	if retired.Plugin && callback != nil {
		callback(retired)
	}
	q.mu.Lock()
	return nil
}
