package station

import (
	"testing"
	"time"

	"github.com/jgilman1337/goradio/internal/player"
)

// TestWaitUntilPositionReturnsWhenCaughtUp does not sleep when the playhead
// already covers the emitted audio.
func TestWaitUntilPositionReturnsWhenCaughtUp(t *testing.T) {
	stop := make(chan struct{})
	waitUntilPosition(stop, func() bool { return true }, func() time.Duration { return time.Second }, time.Second)
}

// TestWaitUntilPositionReturnsWhenPaused does not wait for a paused playhead.
func TestWaitUntilPositionReturnsWhenPaused(t *testing.T) {
	stop := make(chan struct{})
	waitUntilPosition(stop, func() bool { return false }, func() time.Duration { return 0 }, time.Minute)
}

// TestWaitUntilPositionHonorsStop unblocks when the station stop channel closes.
func TestWaitUntilPositionHonorsStop(t *testing.T) {
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		waitUntilPosition(stop, func() bool { return true }, func() time.Duration { return 0 }, time.Hour)
		close(done)
	}()
	close(stop)
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("waitUntilPosition did not return after stop")
	}
}

// TestWaitUntilPlayheadCapsAtTotalLength returns when the playhead cannot
// advance past the song length, even if emitted audio is longer.
func TestWaitUntilPlayheadCapsAtTotalLength(t *testing.T) {
	ph := player.NewPlayheadWithConfig(player.Config{
		PauseAfter:      -1,
		TotalLength:     time.Second,
		InitialPosition: time.Second,
	})
	s := &Station{Playhead: ph, stop: make(chan struct{})}
	done := make(chan struct{})
	go func() {
		s.waitUntilPlayhead(time.Hour)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("waitUntilPlayhead hung because emitted exceeded TotalLength")
	}
}

// TestWaitPublishedPaceSleepsAboutChunkDuration blocks for roughly one chunk
// of wall time without requiring a wall-clock playhead advance.
func TestWaitPublishedPaceSleepsAboutChunkDuration(t *testing.T) {
	ph := player.NewPlayheadWithConfig(player.Config{
		PauseAfter:      -1,
		TotalLength:     time.Minute,
		InitialPosition: 0,
		PublishDriven:   true,
	})
	ph.AddListener()
	s := &Station{Playhead: ph, stop: make(chan struct{})}
	start := time.Now()
	s.waitPublishedPace(time.Second)
	if elapsed := time.Since(start); elapsed < 900*time.Millisecond {
		t.Fatalf("waitPublishedPace = %s, want about 1s", elapsed)
	}
}

// TestWaitForRealTimePaceWaitsForPlayheadAdvance blocks until the playhead
// moves forward by chunkDuration even when it started ahead of emitted audio.
func TestWaitForRealTimePaceWaitsForPlayheadAdvance(t *testing.T) {
	ph := player.NewPlayheadWithConfig(player.Config{
		PauseAfter:      -1,
		TotalLength:     time.Minute,
		InitialPosition: 10 * time.Second,
	})
	s := &Station{Playhead: ph, stop: make(chan struct{})}
	start := time.Now()
	s.waitForRealTimePace(time.Second)
	if elapsed := time.Since(start); elapsed < 900*time.Millisecond {
		t.Fatalf("waitForRealTimePace = %s, want about 1s", elapsed)
	}
}

// TestByteRateDurationScalesEncodedSizeToOneSecondOfChunkSize checks the
// fallback used when granule or frame parsing finds no timestamps.
func TestByteRateDurationScalesEncodedSizeToOneSecondOfChunkSize(t *testing.T) {
	got := byteRateDuration(12000, 24000)
	if got != 500*time.Millisecond {
		t.Fatalf("byteRateDuration = %s, want 500ms", got)
	}
}

// TestPublishedChunkPaceMatchesByteRate checks one second of wall time per
// nominal chunk byte size at the configured stream bitrate.
func TestPublishedChunkPaceMatchesByteRate(t *testing.T) {
	const chunkSize = 24000
	got := publishedChunkPace(chunkSize, chunkSize)
	if got != time.Second {
		t.Fatalf("publishedChunkPace = %s, want 1s", got)
	}
}

// TestPublishedChunkPaceScalesPartialChunks checks non-full ReadFull sizes at
// the same bytes-per-second rate.
func TestPublishedChunkPaceScalesPartialChunks(t *testing.T) {
	const chunkSize = 24000
	got := publishedChunkPace(12000, chunkSize)
	if got != 500*time.Millisecond {
		t.Fatalf("publishedChunkPace = %s, want 500ms", got)
	}
}
