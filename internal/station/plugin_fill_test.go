package station

import (
	"log/slog"
	"testing"

	"github.com/jgilman1337/goradio/internal/player"
	"github.com/jgilman1337/goradio/internal/queue"
)

// TestSkipPlayingFillerStartsPlugin replaces a library song on the playhead
// when a plugin item is already queued next.
func TestSkipPlayingFillerStartsPlugin(t *testing.T) {
	q := queue.New(queue.Config{PrevQueueSize: 2, NextQueueSize: 2})
	q.SetSkipLibraryRefill(true)
	q.SetCurrent(&queue.Song{Title: "Bed", Path: "bed.mp3"})
	if err := q.EnqueueNext(&queue.Song{Title: "Show", Path: "show.wav", Plugin: true}); err != nil {
		t.Fatalf("enqueue plugin: %v", err)
	}
	station := &Station{
		Logger:   slog.New(slog.DiscardHandler),
		Queue:    q,
		Playhead: player.NewPlayheadWithConfig(player.Config{PauseAfter: -1}),
	}
	if !station.skipPlayingFiller(station.Logger) {
		t.Fatal("expected the filler to be skipped")
	}
	current := station.Queue.Current()
	if current == nil || current.Title != "Show" || !current.Plugin {
		t.Fatalf("current = %+v", current)
	}
	if station.skipPlayingFiller(station.Logger) {
		t.Fatal("a plugin song should keep playing")
	}
}
