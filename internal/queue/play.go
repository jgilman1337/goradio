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

	if q.CurrentSong != nil {
		if err := q.PrevSongs.TryWriteOne(q.CurrentSong); err != nil {
			return fmt.Errorf("station: enqueue previous song: %w", err)
		}
	}

	q.CurrentSong = next

	loadErr := q.LoadNext()
	if playhead != nil {
		playhead.Rewind(q.CurrentSong.Duration)
	}
	if loadErr != nil {
		return fmt.Errorf("station: replenish next song: %w", loadErr)
	}

	return nil
}

// AdvanceAtSongEnd advances to the next song when the current one has finished.
// It returns true when a new song was started.
func (q *Queue) AdvanceAtSongEnd(playhead *player.Playhead) (bool, error) {
	if playhead == nil || q.CurrentSong == nil {
		return false, nil
	}
	if playhead.TotalLength() > 0 && playhead.Remaining() > 0 {
		return false, nil
	}

	err := q.Play(playhead)
	if err != nil {
		if errors.Is(err, ErrNoSongs) {
			return true, err
		}
		return false, err
	}
	return true, nil
}
