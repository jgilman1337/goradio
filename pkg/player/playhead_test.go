package player

import (
	"sync"
	"testing"
	"time"
)

// testClock lets tests advance time without waiting for real playback time to
// pass.
type testClock struct {
	mu  sync.Mutex
	now time.Time
}

// TestDefaultConfig verifies the package defaults used by new stations.
func TestDefaultConfig(t *testing.T) {
	config := DefaultConfig()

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

func (c *testClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

// Advance moves the fake clock forward by d.
func (c *testClock) Advance(d time.Duration) {
	c.mu.Lock()
	c.now = c.now.Add(d)
	c.mu.Unlock()
}

// TestPlayheadAdvancesOnlyWithListeners verifies that idle time does not
// advance the source position.
func TestPlayheadAdvancesOnlyWithListeners(t *testing.T) {
	clock := &testClock{now: time.Unix(0, 0)}
	p := NewPlayheadWithConfig(Config{
		InitialPosition: time.Second,
		PauseAfter:      0,
		Clock:           clock,
	})

	clock.Advance(10 * time.Second)
	// The initial position remains unchanged before the first connection.
	if got := p.Position(); got != time.Second {
		t.Fatalf("position before listener = %s, want 1s", got)
	}

	p.AddListener()
	clock.Advance(1500 * time.Millisecond)
	// Playback advances only during the connected interval.
	if got := p.Position(); got != 2500*time.Millisecond {
		t.Fatalf("position while playing = %s, want 2.5s", got)
	}

	p.RemoveListener()
	clock.Advance(5 * time.Second)
	// Removing the final listener freezes the committed position.
	if got := p.Position(); got != 2500*time.Millisecond {
		t.Fatalf("position after pause = %s, want 2.5s", got)
	}
}

// TestPlayheadStartsPausedWithEnabledIdlePolicy verifies that configured idle
// pausing prevents playback from starting before the first listener.
func TestPlayheadStartsPausedWithEnabledIdlePolicy(t *testing.T) {
	clock := &testClock{now: time.Unix(0, 0)}
	p := NewPlayheadWithConfig(Config{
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

// TestPlayheadTracksTotalLength verifies that reported positions and seeks
// cannot move beyond the known end of a song.
func TestPlayheadTracksTotalLength(t *testing.T) {
	clock := &testClock{now: time.Unix(0, 0)}
	p := NewPlayheadWithConfig(Config{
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

// TestPlayheadRewindStartsNewSong verifies that a track transition resets
// position and duration without changing playback state.
func TestPlayheadRewindStartsNewSong(t *testing.T) {
	clock := &testClock{now: time.Unix(0, 0)}
	p := NewPlayheadWithConfig(Config{Clock: clock})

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

// TestPlayheadDelaysPauseAndReconnectCancelsIt verifies the idle grace period
// and protects against a stale timer pausing a newly connected session.
func TestPlayheadDelaysPauseAndReconnectCancelsIt(t *testing.T) {
	clock := &testClock{now: time.Unix(0, 0)}
	p := NewPlayheadWithConfig(Config{
		PauseAfter: 40 * time.Millisecond,
		Clock:      clock,
	})

	p.AddListener()
	clock.Advance(time.Second)
	p.RemoveListener()
	clock.Advance(2 * time.Second)
	// Reconnecting before the timer expires must cancel that idle period.
	p.AddListener()

	time.Sleep(60 * time.Millisecond)
	if !p.Playing() {
		t.Fatal("playhead paused even though a listener reconnected")
	}

	p.RemoveListener()
	// Wait for the second idle period to expire.
	time.Sleep(60 * time.Millisecond)
	if p.Playing() {
		t.Fatal("playhead still playing after idle pause")
	}
	if got := p.Position(); got != time.Second {
		t.Fatalf("saved position = %s, want 1s", got)
	}
}

// TestPlayheadNegativePauseAfterDisablesIdlePause verifies that a negative
// PauseAfter keeps playback running without listeners.
func TestPlayheadNegativePauseAfterDisablesIdlePause(t *testing.T) {
	clock := &testClock{now: time.Unix(0, 0)}
	p := NewPlayheadWithConfig(Config{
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

// TestPlayheadListenerCountIsBalanced verifies duplicate removals are ignored
// and multiple listeners are counted independently.
func TestPlayheadListenerCountIsBalanced(t *testing.T) {
	p := NewPlayhead(0, 0)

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

// TestPlayheadSeek verifies seeking changes the source position while
// preserving active playback.
func TestPlayheadSeek(t *testing.T) {
	clock := &testClock{now: time.Unix(0, 0)}
	p := NewPlayheadWithConfig(Config{Clock: clock})

	p.AddListener()
	clock.Advance(time.Second)
	p.Seek(10 * time.Second)
	clock.Advance(500 * time.Millisecond)

	if got := p.Position(); got != 10500*time.Millisecond {
		t.Fatalf("position after seek = %s, want 10.5s", got)
	}
}

// TestStoreReusesStationPlayheads verifies station IDs map to stable,
// independent playhead instances.
func TestStoreReusesStationPlayheads(t *testing.T) {
	s := NewStore(Config{PauseAfter: time.Minute})

	first := s.Get("main")
	if got := s.Get("main"); got != first {
		t.Fatal("store returned different playhead for the same station")
	}
	if got := s.Len(); got != 1 {
		t.Fatalf("store length = %d, want 1", got)
	}
	if got := s.Get("secondary"); got == first {
		t.Fatal("store reused playhead across stations")
	}
}
