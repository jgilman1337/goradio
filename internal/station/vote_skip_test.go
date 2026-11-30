package station

import (
	"log/slog"
	"testing"
	"time"

	"github.com/jgilman1337/goradio/internal/player"
	"github.com/jgilman1337/goradio/internal/queue"
)

// TestVotesRequiredRoundsTwoThirdsUp checks the skip threshold.
func TestVotesRequiredRoundsTwoThirdsUp(t *testing.T) {
	cases := []struct {
		listeners int
		want      int
	}{
		{listeners: 0, want: 1},
		{listeners: 1, want: 1},
		{listeners: 2, want: 2},
		{listeners: 3, want: 2},
		{listeners: 4, want: 3},
	}
	for _, tc := range cases {
		if got := votesRequired(tc.listeners); got != tc.want {
			t.Fatalf("votesRequired(%d) = %d, want %d", tc.listeners, got, tc.want)
		}
	}
}

// TestVoteSkipNeedsTwoThirds keeps a song playing until two of three listeners vote.
func TestVoteSkipNeedsTwoThirds(t *testing.T) {
	current := NewStationBuilderWithID("vote-skip").
		WithPlayheadConfig(player.Config{PauseAfter: -1}).
		Build()
	current.Logger = slog.New(slog.DiscardHandler)
	current.voteListeners = func() int { return 3 }
	current.Queue = queue.New(queue.Config{PrevQueueSize: 2, NextQueueSize: 2})
	current.Queue.SetSkipLibraryRefill(true)
	current.Queue.SetCurrent(&queue.Song{Title: "Now", Path: "now.mp3", Duration: time.Minute})
	if err := current.Queue.EnqueueNext(&queue.Song{Title: "Later", Path: "later.mp3", Duration: time.Minute}); err != nil {
		t.Fatal(err)
	}
	current.Playhead.Rewind(time.Minute)

	first, err := current.VoteSkip("alice")
	if err != nil {
		t.Fatal(err)
	}
	if first.Skipped || first.Votes != 1 || first.Required != 2 {
		t.Fatalf("first vote = %+v", first)
	}
	if current.Queue.Current().Title != "Now" {
		t.Fatalf("current = %s", current.Queue.Current().Title)
	}

	repeat, err := current.VoteSkip("alice")
	if err != nil {
		t.Fatal(err)
	}
	if repeat.Skipped || repeat.Votes != 1 {
		t.Fatalf("repeat vote = %+v", repeat)
	}

	second, err := current.VoteSkip("bob")
	if err != nil {
		t.Fatal(err)
	}
	if !second.Skipped || second.Votes != 2 {
		t.Fatalf("second vote = %+v", second)
	}
	if current.Queue.Current().Title != "Later" {
		t.Fatalf("current = %+v", current.Queue.Current())
	}
}
