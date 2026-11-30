package station

import (
	"log/slog"
	"testing"
	"time"

	"github.com/jgilman1337/goradio/internal/player"
	"github.com/jgilman1337/goradio/internal/queue"
)

// idleSkipClock is a deterministic clock for idle-skip tests.
type idleSkipClock struct {
	// now is the instant returned by Now.
	now time.Time
}

// Now returns the current fake time.
func (c *idleSkipClock) Now() time.Time {
	return c.now
}

// TestSkipSongAfterIdleAdvancesWhenEmptyLongEnough starts the next song once
// the station has been without listeners for the configured duration.
func TestSkipSongAfterIdleAdvancesWhenEmptyLongEnough(t *testing.T) {
	clock := &idleSkipClock{now: time.Unix(0, 0)}
	current := NewStationBuilderWithID("idle-skip").
		WithPlayheadConfig(player.Config{
			PauseAfter:    0,
			SkipAfterIdle: time.Hour,
			Clock:         clock,
		}).
		Build()
	current.Logger = slog.New(slog.DiscardHandler)
	current.Queue = queue.New(queue.Config{PrevQueueSize: 2, NextQueueSize: 2})
	current.Queue.SetSkipLibraryRefill(true)
	current.Queue.SetCurrent(&queue.Song{Title: "Stale", Path: "stale.mp3", Duration: time.Minute})
	if err := current.Queue.EnqueueNext(&queue.Song{Title: "Fresh", Path: "fresh.mp3", Duration: time.Minute}); err != nil {
		t.Fatal(err)
	}
	current.Playhead.Rewind(time.Minute)

	clock.now = clock.now.Add(30 * time.Minute)
	if current.skipSongAfterIdle() {
		t.Fatal("skipped before the idle threshold")
	}
	if current.Queue.Current().Title != "Stale" {
		t.Fatalf("current = %s", current.Queue.Current().Title)
	}

	clock.now = clock.now.Add(30 * time.Minute)
	if !current.skipSongAfterIdle() {
		t.Fatal("did not skip after the idle threshold")
	}
	if current.Queue.Current().Title != "Fresh" {
		t.Fatalf("current = %s", current.Queue.Current().Title)
	}
	if current.Playhead.Playing() {
		t.Fatal("playhead resumed before the listener was registered")
	}
	if current.Playhead.Position() != 0 {
		t.Fatalf("position = %s, want the start of the next song", current.Playhead.Position())
	}

	current.Playhead.AddListener()
	if !current.Playhead.Playing() {
		t.Fatal("returning listener did not resume the next song")
	}
	if current.skipSongAfterIdle() {
		t.Fatal("skipped again while the listener is connected")
	}
	if current.Queue.Current().Title != "Fresh" {
		t.Fatalf("current = %s", current.Queue.Current().Title)
	}
}
