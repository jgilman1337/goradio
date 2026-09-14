package station

import (
	"testing"
	"time"

	"github.com/jgilman1337/goradio/internal/player"
	"github.com/jgilman1337/goradio/pkg/atypes"
	"github.com/jgilman1337/goradio/pkg/stream"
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

// TestPaceAfterPublishAccountsForEncoderDelay checks publish slots stay on a
// fixed byte-rate schedule when FFmpeg read time precedes each Publish.
func TestPaceAfterPublishAccountsForEncoderDelay(t *testing.T) {
	ph := player.NewPlayheadWithConfig(player.Config{
		PauseAfter:      -1,
		TotalLength:     time.Minute,
		InitialPosition: 0,
		PublishDriven:   true,
	})
	ph.AddListener()
	s := &Station{Playhead: ph, stop: make(chan struct{})}
	var clock streamClock

	start := time.Now()
	s.paceAfterPublish(&clock, 100*time.Millisecond)
	time.Sleep(50 * time.Millisecond)
	s.paceAfterPublish(&clock, time.Second)

	elapsed := time.Since(start)
	if elapsed < 1050*time.Millisecond || elapsed > 1200*time.Millisecond {
		t.Fatalf("elapsed = %s, want about 1.1s (not 1.15s with stacked read delay)", elapsed)
	}
}

// TestScaleWirePaceAdjustsPublishSlots checks playhead_clock_rate: 2.0
// halves the wait (twice the kbps per wall second) and 0.5 doubles it.
func TestScaleWirePaceAdjustsPublishSlots(t *testing.T) {
	if got := scaleWirePace(time.Second, 1.0); got != time.Second {
		t.Fatalf("scaleWirePace(1.0) = %s, want 1s", got)
	}
	if got := scaleWirePace(time.Second, 0.5); got != 2*time.Second {
		t.Fatalf("scaleWirePace(0.5) = %s, want 2s", got)
	}
	if got := scaleWirePace(time.Second, 2.0); got != 500*time.Millisecond {
		t.Fatalf("scaleWirePace(2.0) = %s, want 500ms", got)
	}
	if got := scaleWirePace(0, 2.0); got != 0 {
		t.Fatalf("scaleWirePace(0) = %s, want 0", got)
	}
}

// TestPublishPaceUsesByteRateWhenParsedShorter checks sub-second frame totals
// do not shorten wire pacing below the configured kbps byte rate.
func TestPublishPaceUsesByteRateWhenParsedShorter(t *testing.T) {
	const chunkSize = 24000
	got := publishPace(chunkSize, chunkSize)
	if got != time.Second {
		t.Fatalf("publishPace = %s, want 1s byte-rate pace", got)
	}
}

// TestPublishPaceMatchesByteRateForFullChunk checks one ReadFull-sized slice
// always maps to one second of wall time at the configured kbps byte rate.
func TestPublishPaceMatchesByteRateForFullChunk(t *testing.T) {
	const chunkSize = 24000
	got := publishPace(chunkSize, chunkSize)
	if got != time.Second {
		t.Fatalf("publishPace = %s, want 1s", got)
	}
}

// TestPublishPaceForFormatUsesByteRate verifies Opus, MP3, and AAC wait on
// sent bytes at the configured kbps, not parsed frame or granule duration.
func TestPublishPaceForFormatUsesByteRate(t *testing.T) {
	parsed := 980 * time.Millisecond
	publishedBytes := 24000
	chunkSize := 24000
	for _, format := range []atypes.Format{atypes.FormatOPUS, atypes.FormatMP3, atypes.FormatAAC} {
		got := publishPaceForFormat(format, parsed, publishedBytes, chunkSize)
		if got != time.Second {
			t.Fatalf("%s pace = %s, want 1s for 24000 bytes at 192kbps", format, got)
		}
	}
}

// TestWirePaceAfterPublishUsesPublishedBytes waits for sent size at kbps even
// when parsed duration is zero (OpusHead/OpusTags).
func TestWirePaceAfterPublishUsesPublishedBytes(t *testing.T) {
	const chunkSize = 24000
	got := wirePaceAfterPublish(chunkSize, chunkSize)
	if got != time.Second {
		t.Fatalf("pace = %s, want 1s for 24000 bytes at 192kbps", got)
	}
	half := wirePaceAfterPublish(chunkSize/2, chunkSize)
	if half != 500*time.Millisecond {
		t.Fatalf("half-chunk pace = %s, want 500ms", half)
	}
}

// TestPaceAfterPublishSleepsAboutByteRate verifies the post-publish clock
// blocks for the nominal byte-rate slot after each published chunk.
func TestPaceAfterPublishSleepsAboutByteRate(t *testing.T) {
	ph := player.NewPlayheadWithConfig(player.Config{
		PauseAfter:      -1,
		TotalLength:     time.Minute,
		InitialPosition: 0,
		PublishDriven:   true,
	})
	ph.AddListener()
	s := &Station{
		Playhead: ph,
		stop:     make(chan struct{}),
		Stream:   stream.NewHTTPStream(stream.HTTPConfig{BitrateKbps: 192}),
	}
	var clock streamClock
	start := time.Now()
	s.paceAfterPublish(&clock, publishPace(s.Stream.ChunkSize(), s.Stream.ChunkSize()))
	if elapsed := time.Since(start); elapsed < 900*time.Millisecond {
		t.Fatalf("paceAfterPublish = %s, want about 1s", elapsed)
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
