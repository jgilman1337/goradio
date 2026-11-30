package player_test

import (
	"sync"
	"testing"
	"time"

	"github.com/jgilman1337/goradio/internal/player"
)

// testClock is a deterministic Clock for playhead tests.
type testClock struct {
	// mu protects now when Advance and Now run concurrently with playhead reads.
	mu sync.Mutex
	// now is the current fake wall-clock time.
	now time.Time
}

// Now returns the current fake wall-clock time.
func (c *testClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	// Serialize with Advance so playhead reads a consistent instant.
	return c.now
}

// Advance moves the fake clock forward by d.
func (c *testClock) Advance(d time.Duration) {
	c.mu.Lock()
	c.now = c.now.Add(d)
	c.mu.Unlock()
}

// TestDefaultConfig checks the station-wide playhead defaults.
func TestDefaultConfig(t *testing.T) {
	config := player.DefaultConfig()

	if config.InitialPosition != 0 {
		t.Fatalf("default initial position = %s, want 0s", config.InitialPosition)
	}
	if config.PauseAfter != 5*time.Second {
		t.Fatalf("default pause duration = %s, want 5s", config.PauseAfter)
	}
	if config.Logger == nil {
		t.Fatal("default logger is nil")
	}
	if config.Clock == nil {
		t.Fatal("default clock is nil")
	}
}

// TestPlayheadAdvancesOnlyWithListeners checks that wall-clock time does not
// move the source position until a listener is connected, and stops after pause.
func TestPlayheadAdvancesOnlyWithListeners(t *testing.T) {
	clock := &testClock{now: time.Unix(0, 0)}
	p := player.NewPlayheadWithConfig(player.Config{
		InitialPosition: time.Second,
		PauseAfter:      0,
		Clock:           clock,
	})

	clock.Advance(10 * time.Second)
	if got := p.Position(); got != time.Second {
		t.Fatalf("position before listener = %s, want 1s", got)
	}

	p.AddListener()
	clock.Advance(1500 * time.Millisecond)
	if got := p.Position(); got != 2500*time.Millisecond {
		t.Fatalf("position while playing = %s, want 2.5s", got)
	}

	p.RemoveListener()
	clock.Advance(5 * time.Second)
	if got := p.Position(); got != 2500*time.Millisecond {
		t.Fatalf("position after pause = %s, want 2.5s", got)
	}
}

// TestPlayheadStartsPausedWithEnabledIdlePolicy checks that a non-negative
// PauseAfter starts the playhead stopped until the first listener.
func TestPlayheadStartsPausedWithEnabledIdlePolicy(t *testing.T) {
	clock := &testClock{now: time.Unix(0, 0)}
	p := player.NewPlayheadWithConfig(player.Config{
		PauseAfter: time.Second,
		Clock:      clock,
	})

	clock.Advance(time.Second)
	if p.Playing() {
		t.Fatal("playhead started before the first listener connected")
	}
	if got := p.Position(); got != 0 {
		t.Fatalf("initial position advanced to %s, want 0s", got)
	}
}

// TestPlayheadTracksTotalLength checks that position is clamped to song length.
func TestPlayheadTracksTotalLength(t *testing.T) {
	clock := &testClock{now: time.Unix(0, 0)}
	p := player.NewPlayheadWithConfig(player.Config{
		TotalLength: 3 * time.Second,
		Clock:       clock,
	})

	p.AddListener()
	clock.Advance(5 * time.Second)
	if got := p.Position(); got != 3*time.Second {
		t.Fatalf("position past song end = %s, want 3s", got)
	}

	p.Seek(10 * time.Second)
	if got := p.Position(); got != 3*time.Second {
		t.Fatalf("seek past song end = %s, want 3s", got)
	}
	if got := p.TotalLength(); got != 3*time.Second {
		t.Fatalf("total length = %s, want 3s", got)
	}
}

// TestPlayheadRewindStartsNewSong checks that Rewind resets position and
// preserves running versus paused state.
func TestPlayheadRewindStartsNewSong(t *testing.T) {
	clock := &testClock{now: time.Unix(0, 0)}
	p := player.NewPlayheadWithConfig(player.Config{Clock: clock})

	p.AddListener()
	clock.Advance(10 * time.Second)
	p.Rewind(2 * time.Minute)
	clock.Advance(time.Second)

	if got := p.Position(); got != time.Second {
		t.Fatalf("position after rewind = %s, want 1s", got)
	}
	if got := p.TotalLength(); got != 2*time.Minute {
		t.Fatalf("total length after rewind = %s, want 2m0s", got)
	}
	if !p.Playing() {
		t.Fatal("rewind paused an active playhead")
	}

	p.RemoveListener()
	p.Rewind(30 * time.Second)
	if p.Playing() {
		t.Fatal("rewind resumed a paused playhead")
	}
	if got := p.Position(); got != 0 {
		t.Fatalf("paused position after rewind = %s, want 0s", got)
	}
}

// TestPlayheadDelaysPauseAndReconnectCancelsIt checks that reconnecting
// before the idle timer fires keeps playback running.
func TestPlayheadDelaysPauseAndReconnectCancelsIt(t *testing.T) {
	clock := &testClock{now: time.Unix(0, 0)}
	p := player.NewPlayheadWithConfig(player.Config{
		PauseAfter: 40 * time.Millisecond,
		Clock:      clock,
	})

	p.AddListener()
	clock.Advance(time.Second)
	p.RemoveListener()
	clock.Advance(2 * time.Second)
	p.AddListener()

	time.Sleep(100 * time.Millisecond)
	if !p.Playing() {
		t.Fatal("playhead paused even though a listener reconnected")
	}

	p.RemoveListener()
	time.Sleep(100 * time.Millisecond)
	if p.Playing() {
		t.Fatal("playhead still playing after idle pause")
	}
	if got := p.Position(); got != 3*time.Second {
		t.Fatalf("saved position = %s, want 3s", got)
	}
}

// TestPlayheadPausesAfterGracePeriod verifies that playback continues during
// the idle grace period and then resumes from the saved position.
func TestPlayheadPausesAfterGracePeriod(t *testing.T) {
	clock := &testClock{now: time.Unix(0, 0)}
	p := player.NewPlayheadWithConfig(player.Config{
		PauseAfter: 40 * time.Millisecond,
		Clock:      clock,
	})

	p.AddListener()
	clock.Advance(time.Second)
	p.RemoveListener()
	clock.Advance(2 * time.Second)

	time.Sleep(100 * time.Millisecond)
	if p.Playing() {
		t.Fatal("playhead still playing after idle grace period")
	}
	if got := p.Position(); got != 3*time.Second {
		t.Fatalf("paused position = %s, want 3s", got)
	}

	p.AddListener()
	if !p.Playing() {
		t.Fatal("playhead did not resume for the first listener")
	}
	clock.Advance(time.Second)
	if got := p.Position(); got != 4*time.Second {
		t.Fatalf("resumed position = %s, want 4s", got)
	}
}

// TestPlayheadIdleSkipDueAfterQuietPeriod is true only once the station has
// been empty for SkipAfterIdle, and a listener clears that window.
func TestPlayheadIdleSkipDueAfterQuietPeriod(t *testing.T) {
	clock := &testClock{now: time.Unix(0, 0)}
	p := player.NewPlayheadWithConfig(player.Config{
		PauseAfter:    0,
		SkipAfterIdle: time.Hour,
		Clock:         clock,
	})

	clock.Advance(59 * time.Minute)
	if _, due := p.IdleSkipDue(); due {
		t.Fatal("idle skip due before the threshold")
	}
	clock.Advance(time.Minute)
	if _, due := p.IdleSkipDue(); !due {
		t.Fatal("idle skip not due after the threshold")
	}

	p.AddListener()
	clock.Advance(2 * time.Hour)
	if _, due := p.IdleSkipDue(); due {
		t.Fatal("idle skip due while a listener is connected")
	}

	p.RemoveListener()
	clock.Advance(30 * time.Minute)
	if _, due := p.IdleSkipDue(); due {
		t.Fatal("idle skip due before a full quiet period after disconnect")
	}
	clock.Advance(30 * time.Minute)
	elapsed, due := p.IdleSkipDue()
	if !due || elapsed < time.Hour {
		t.Fatalf("idle skip after disconnect = %s due=%v, want at least 1h", elapsed, due)
	}
}

// TestPlayheadIdleSkipDisabledWithoutThreshold keeps the paused song when
// SkipAfterIdle is unset, and when the station never pauses.
func TestPlayheadIdleSkipDisabledWithoutThreshold(t *testing.T) {
	clock := &testClock{now: time.Unix(0, 0)}
	paused := player.NewPlayheadWithConfig(player.Config{
		PauseAfter: 0,
		Clock:      clock,
	})
	clock.Advance(48 * time.Hour)
	if _, due := paused.IdleSkipDue(); due {
		t.Fatal("idle skip due when the station did not opt in")
	}

	alwaysOn := player.NewPlayheadWithConfig(player.Config{
		PauseAfter:    -time.Second,
		SkipAfterIdle: time.Hour,
		Clock:         clock,
	})
	alwaysOn.AddListener()
	alwaysOn.RemoveListener()
	clock.Advance(2 * time.Hour)
	if _, due := alwaysOn.IdleSkipDue(); due {
		t.Fatal("idle skip due while idle pausing is disabled")
	}
}

// TestPlayheadNegativePauseAfterDisablesIdlePause checks that a negative
// PauseAfter keeps the playhead advancing with zero listeners.
func TestPlayheadNegativePauseAfterDisablesIdlePause(t *testing.T) {
	clock := &testClock{now: time.Unix(0, 0)}
	p := player.NewPlayheadWithConfig(player.Config{
		PauseAfter: -time.Second,
		Clock:      clock,
	})

	p.AddListener()
	clock.Advance(time.Second)
	p.RemoveListener()
	clock.Advance(3 * time.Second)

	if !p.Playing() {
		t.Fatal("playhead paused even though idle pausing is disabled")
	}
	if got := p.Position(); got != 4*time.Second {
		t.Fatalf("position = %s, want 4s", got)
	}
}

// TestPlayheadListenerCountIsBalanced checks that extra RemoveListener calls
// are ignored and Add/Remove stay consistent.
func TestPlayheadListenerCountIsBalanced(t *testing.T) {
	p := player.NewPlayhead(0, 0)

	p.RemoveListener()
	p.AddListener()
	p.AddListener()
	p.RemoveListener()
	if got := p.ListenerCount(); got != 1 {
		t.Fatalf("listener count = %d, want 1", got)
	}
	p.RemoveListener()
	p.RemoveListener()
	if got := p.ListenerCount(); got != 0 {
		t.Fatalf("listener count = %d, want 0", got)
	}
}

// TestPlayheadSeek checks that seeking while playing continues elapsed time
// from the new position.
func TestPlayheadSeek(t *testing.T) {
	clock := &testClock{now: time.Unix(0, 0)}
	p := player.NewPlayheadWithConfig(player.Config{Clock: clock})

	p.AddListener()
	clock.Advance(time.Second)
	p.Seek(10 * time.Second)
	clock.Advance(500 * time.Millisecond)

	if got := p.Position(); got != 10500*time.Millisecond {
		t.Fatalf("position after seek = %s, want 10.5s", got)
	}
}

// TestPlayheadSnapshotIsConsistent checks that Snapshot reads clock state
// from one lock and that Rewind increments SongEpoch and reanchors StartedAt.
func TestPlayheadSnapshotIsConsistent(t *testing.T) {
	clock := &testClock{now: time.Unix(0, 0)}
	p := player.NewPlayheadWithConfig(player.Config{
		Clock:       clock,
		TotalLength: 30 * time.Second,
		PauseAfter:  -1,
	})
	p.Rewind(30 * time.Second)
	p.AddListener()
	clock.Advance(5 * time.Second)

	snap := p.Snapshot()
	if !snap.Playing {
		t.Fatal("snapshot playing = false")
	}
	if snap.SongEpoch != 1 {
		t.Fatalf("snapshot song_epoch = %d, want 1 after Rewind", snap.SongEpoch)
	}
	if snap.StartedAt.IsZero() {
		t.Fatal("snapshot started_at is zero")
	}
	if snap.Position != 5*time.Second {
		t.Fatalf("snapshot position = %s, want 5s", snap.Position)
	}
	if snap.Remaining != 25*time.Second {
		t.Fatalf("snapshot remaining = %s, want 25s", snap.Remaining)
	}
	if snap.Listeners != 1 {
		t.Fatalf("snapshot listeners = %d, want 1", snap.Listeners)
	}
	if snap.TotalLength != 30*time.Second {
		t.Fatalf("snapshot length = %s, want 30s", snap.TotalLength)
	}

	p.Rewind(20 * time.Second)
	second := p.Snapshot()
	if second.SongEpoch != snap.SongEpoch+1 {
		t.Fatalf("song_epoch after second Rewind = %d, want %d", second.SongEpoch, snap.SongEpoch+1)
	}
	if !second.StartedAt.After(snap.StartedAt) && !second.StartedAt.Equal(clock.Now()) {
		t.Fatalf("started_at after Rewind = %s, want reanchor at %s", second.StartedAt, clock.Now())
	}
}

// TestPublishDrivenPlayheadAdvancesOnlyOnAdvance checks that wall time does
// not move the playhead until Advance commits published audio duration.
func TestPublishDrivenPlayheadAdvancesOnlyOnAdvance(t *testing.T) {
	clock := &testClock{now: time.Unix(0, 0)}
	p := player.NewPlayheadWithConfig(player.Config{
		PauseAfter:    -1,
		TotalLength:   time.Minute,
		PublishDriven: true,
		Clock:         clock,
	})
	p.AddListener()

	clock.Advance(5 * time.Second)
	if got := p.Position(); got != 0 {
		t.Fatalf("position before Advance = %s, want 0s", got)
	}

	p.Advance(1500 * time.Millisecond)
	if got := p.Position(); got != 1500*time.Millisecond {
		t.Fatalf("position after Advance = %s, want 1.5s", got)
	}

	clock.Advance(10 * time.Second)
	if got := p.Position(); got != 1500*time.Millisecond {
		t.Fatalf("position after idle wall time = %s, want 1.5s", got)
	}
}

// TestPublishDrivenPlayheadInterpolatesDuringWirePace checks that
// AdvancePublished ramps Position between publish boundaries.
func TestPublishDrivenPlayheadInterpolatesDuringWirePace(t *testing.T) {
	clock := &testClock{now: time.Unix(0, 0)}
	p := player.NewPlayheadWithConfig(player.Config{
		PauseAfter:    -1,
		TotalLength:   time.Minute,
		PublishDriven: true,
		Clock:         clock,
	})
	p.AddListener()

	p.AdvancePublished(1000*time.Millisecond, 1000*time.Millisecond)
	if got := p.CommittedPosition(); got != 1000*time.Millisecond {
		t.Fatalf("committed position = %s, want 1s", got)
	}
	if got := p.Position(); got != 0 {
		t.Fatalf("position at publish start = %s, want 0s", got)
	}

	clock.Advance(500 * time.Millisecond)
	if got := p.Position(); got != 500*time.Millisecond {
		t.Fatalf("position mid-ramp = %s, want 500ms", got)
	}

	clock.Advance(500 * time.Millisecond)
	if got := p.Position(); got != 1000*time.Millisecond {
		t.Fatalf("position at ramp end = %s, want 1s", got)
	}

	clock.Advance(5 * time.Second)
	if got := p.Position(); got != 1000*time.Millisecond {
		t.Fatalf("position after idle wall time = %s, want 1s", got)
	}
}
