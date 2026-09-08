package station

import "sync"

// playingHub fans out coalesced now-playing wakeups to websocket subscribers.
// HTTP handlers turn each wakeup into a PlayingResponse; this type does not
// know about JSON. Each subscriber channel has buffer 1 so a burst of queue
// fills becomes a single snapshot if the client has not read yet.
type playingHub struct {
	// mu guards subs during subscribe, notify, and shutdown.
	mu sync.Mutex

	// subs is the set of wakeup channels currently registered.
	subs map[chan struct{}]struct{}
}

// newPlayingHub creates an empty subscriber set for a station.
func newPlayingHub() *playingHub {
	return &playingHub{subs: make(map[chan struct{}]struct{})}
}

// SubscribePlaying registers for discrete now-playing changes: song start,
// pause, resume, and queue membership. Position is not ticked; clients
// interpolate from the snapshot's server_time. The channel is closed when
// the station stops or the subscriber unsubscribes.
func (s *Station) SubscribePlaying() (<-chan struct{}, func()) {
	// A station without a hub cannot notify; return an already-closed
	// channel so callers range/select to completion instead of blocking.
	if s == nil || s.playing == nil {
		ch := make(chan struct{})
		close(ch)
		return ch, func() {}
	}

	// Buffer 1 coalesces notifies: send succeeds if empty, default-drops
	// if the subscriber still has a pending wakeup.
	hub := s.playing
	ch := make(chan struct{}, 1)
	hub.mu.Lock()
	hub.subs[ch] = struct{}{}
	hub.mu.Unlock()

	// Unsubscribe is idempotent so Stop and the websocket defer can both
	// call it without double-closing the channel.
	var once sync.Once
	unsub := func() {
		once.Do(func() {
			hub.mu.Lock()
			defer hub.mu.Unlock()
			if _, ok := hub.subs[ch]; ok {
				// Still registered; close so the websocket select unblocks.
				delete(hub.subs, ch)
				close(ch)
			}
		})
	}
	return ch, unsub
}

// NotifyPlaying wakes websocket subscribers. Extra notifies coalesce while a
// subscriber still has a pending wakeup. Callers must not hold Playhead.mu
// or Queue.mu; this only signals, it does not build JSON.
func (s *Station) NotifyPlaying() {
	if s == nil || s.playing == nil {
		// No hub means there are no websocket subscribers to wake.
		return
	}

	s.playing.mu.Lock()
	defer s.playing.mu.Unlock()
	for ch := range s.playing.subs {
		select {
		case ch <- struct{}{}:
			// Subscriber will read a snapshot on its own goroutine.
		default:
			// Already has an unread wakeup; skip so we never block workers.
		}
	}
}

// closePlayingSubs closes every subscriber channel so websocket handlers
// exit when the station stops. Stop must call this after workers finish
// so a late NotifyPlaying cannot send on a closed channel.
func (s *Station) closePlayingSubs() {
	if s == nil || s.playing == nil {
		return
	}

	s.playing.mu.Lock()
	defer s.playing.mu.Unlock()
	for ch := range s.playing.subs {
		close(ch)
	}
	s.playing.subs = make(map[chan struct{}]struct{})
}
