package player

import (
	"sync"
	"testing"
	"time"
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

func TestPlayheadAdvancesOnlyWithListeners(t *testing.T) {
	clock := &testClock{now: time.Unix(0, 0)}
	p := NewPlayheadWithConfig(Config{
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
