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

// Play advances the queue to the next song and starts playback on playhead.
//
// The current song moves into the previous queue, the next song becomes
// current, a new song is loaded into the next queue, and playhead is rewound
// to the start of the new current song. Call this when playback is ready to
// start and again when the current song ends.
func (q *Queue) Play(playhead *player.Playhead) error {
	q.mu.Lock()
	defer q.mu.Unlock()

	next, err := q.NextSongs.TryReadOne()
	if err != nil {
		if errors.Is(err, argcv.ErrIsEmpty) {
			return ErrNoNextSong
		}
		return fmt.Errorf("station: dequeue next song: %w", err)
	}

	// Keep the song that just finished in history, with fallback art if needed.
	if q.CurrentSong != nil {
		if err := q.EnqueuePrev(q.CurrentSong); err != nil {
			return fmt.Errorf("station: enqueue previous song: %w", err)
		}
	}

	q.setCurrent(next)

	// Refill upcoming after promoting next; Rewind even if refill fails so
	// the current song can still play.
	loadErr := q.LoadNext()
	if playhead != nil {
		// Rewind uses audible length; OnSong then wakes websocket clients.
		playhead.Rewind(q.CurrentSong.PlayableDuration())
	}
	if loadErr != nil {
		return fmt.Errorf("station: replenish next song: %w", loadErr)
	}

	return nil
}

// AdvanceAtSongEnd advances to the next song after the current source is exhausted.
// It returns true when a new song was started.
func (q *Queue) AdvanceAtSongEnd(playhead *player.Playhead) (bool, error) {
	if q.CurrentSong == nil {
		return false, nil
	}

	err := q.Play(playhead)
	if err != nil {
		// ErrNoSongs means the new current song started but the next slot
		// could not be refilled. Still treat that as an advance.
		if errors.Is(err, ErrNoSongs) {
			return true, err
		}
		return false, err
	}
	return true, nil
}
