package player_test

import (
	"sync"
	"testing"
	"time"

	"github.com/jgilman1337/goradio/internal/player"
)

type testClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *testClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *testClock) Advance(d time.Duration) {
	c.mu.Lock()
	c.now = c.now.Add(d)
	c.mu.Unlock()
}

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

	time.Sleep(60 * time.Millisecond)
	if !p.Playing() {
		t.Fatal("playhead paused even though a listener reconnected")
	}

	p.RemoveListener()
	time.Sleep(60 * time.Millisecond)
	if p.Playing() {
		t.Fatal("playhead still playing after idle pause")
	}
	if got := p.Position(); got != time.Second {
		t.Fatalf("saved position = %s, want 1s", got)
	}
}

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
