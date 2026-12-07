package station

import "sync"

const (
	// PlayingEventPlaybackStart is the first song loaded onto the playhead.
	PlayingEventPlaybackStart PlayingEvent = "playback_start"
	// PlayingEventPlaybackStop means the current song ended and nothing replaced it.
	PlayingEventPlaybackStop PlayingEvent = "playback_stop"
	// PlayingEventPause means the playhead stopped advancing.
	PlayingEventPause PlayingEvent = "pause"
	// PlayingEventUnpause means the playhead started advancing again.
	PlayingEventUnpause PlayingEvent = "unpause"
	// PlayingEventSongEOF means the current encode reached its end.
	PlayingEventSongEOF PlayingEvent = "song_eof"
	// PlayingEventSongSkip means listeners voted the current song forward.
	PlayingEventSongSkip PlayingEvent = "song_skip"
	// PlayingEventSongIdleSkip means the station skipped a song after being empty.
	PlayingEventSongIdleSkip PlayingEvent = "song_idle_skip"
	// PlayingEventSongUnplayable means the current song could not be encoded.
	PlayingEventSongUnplayable PlayingEvent = "song_unplayable"
	// PlayingEventQueueUpdate means upcoming or recent songs changed.
	PlayingEventQueueUpdate PlayingEvent = "queue_update"
	// PlayingEventVoteUpdate means the skip tally changed and the song did not.
	PlayingEventVoteUpdate PlayingEvent = "vote_update"
	// PlayingEventUpdate is a snapshot refresh with no listener hook.
	PlayingEventUpdate PlayingEvent = "update"

	// playingEventQueueMax is how many distinct events one subscriber can hold.
	playingEventQueueMax = 32
)

// PlayingEvent is the reason a now-playing websocket frame was sent.
type PlayingEvent string

// playingSubscriber queues event reasons behind one wakeup.
type playingSubscriber struct {
	// pending is the event reasons not yet written to this client.
	pending []PlayingEvent
}

// playingHub fans out now-playing events to websocket subscribers.
// HTTP handlers turn each event into a PlayingResponse; this type does not
// know about JSON. Duplicate reasons sitting at the tail of a subscriber's
// queue collapse into one, so a burst of identical queue fills is one frame.
type playingHub struct {
	// mu guards subs during subscribe, notify, and shutdown.
	mu sync.Mutex

	// subs is the set of wakeup channels currently registered.
	subs map[chan struct{}]*playingSubscriber
}

// newPlayingHub creates an empty subscriber set for a station.
func newPlayingHub() *playingHub {
	return &playingHub{subs: make(map[chan struct{}]*playingSubscriber)}
}

// SubscribePlaying registers for discrete now-playing changes: song start,
// pause, unpause, and queue membership. Position is not ticked; clients
// interpolate from the snapshot's server_time. The channel is closed when
// the station stops or the subscriber unsubscribes. take returns the events
// queued for this subscriber since the previous take.
func (s *Station) SubscribePlaying() (<-chan struct{}, func() []PlayingEvent, func()) {
	// A station without a hub cannot notify; return an already-closed
	// channel so callers range/select to completion instead of blocking.
	if s == nil || s.playing == nil {
		ch := make(chan struct{})
		close(ch)
		return ch, func() []PlayingEvent { return nil }, func() {}
	}

	// Buffer 1 coalesces wakeups. The event list keeps every distinct reason
	// even when the wakeup itself is already pending.
	hub := s.playing
	ch := make(chan struct{}, 1)
	hub.mu.Lock()
	hub.subs[ch] = &playingSubscriber{}
	hub.mu.Unlock()

	// take hands the queued reasons to the websocket writer.
	take := func() []PlayingEvent {
		hub.mu.Lock()
		defer hub.mu.Unlock()
		sub, ok := hub.subs[ch]
		if !ok || len(sub.pending) == 0 {
			return nil
		}
		events := sub.pending
		sub.pending = nil
		return events
	}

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
	return ch, take, unsub
}

// NotifyPlaying wakes websocket subscribers with a generic snapshot refresh.
// Callers that know the reason should use NotifyPlayingEvent. Callers must
// not hold Playhead.mu or Queue.mu.
func (s *Station) NotifyPlaying() {
	s.NotifyPlayingEvent(PlayingEventUpdate)
}

// NotifyPlayingEvent wakes websocket subscribers with a named station event.
// Extra wakeups coalesce while a subscriber still has an unread signal, but
// the event itself stays queued. Callers must not hold Playhead.mu or Queue.mu.
func (s *Station) NotifyPlayingEvent(event PlayingEvent) {
	if s == nil || s.playing == nil {
		// No hub means there are no websocket subscribers to wake.
		return
	}
	if event == "" {
		event = PlayingEventUpdate
	}

	s.playing.mu.Lock()
	defer s.playing.mu.Unlock()
	for ch, sub := range s.playing.subs {
		// A repeated reason does not need its own frame.
		if n := len(sub.pending); n > 0 && sub.pending[n-1] == event {
			select {
			case ch <- struct{}{}:
				// Subscriber will read a snapshot on its own goroutine.
			default:
				// Already has an unread wakeup; the queued reason is enough.
			}
			continue
		}
		if len(sub.pending) >= playingEventQueueMax {
			// Drop the oldest reason so a stuck client cannot grow without bound.
			sub.pending = append(sub.pending[1:], event)
		} else {
			sub.pending = append(sub.pending, event)
		}
		select {
		case ch <- struct{}{}:
			// Subscriber will read a snapshot on its own goroutine.
		default:
			// Already has an unread wakeup; skip so we never block workers.
		}
	}
}

// armSongEvent records why the next playhead rewind happened.
func (s *Station) armSongEvent(event PlayingEvent) {
	if s == nil {
		return
	}
	s.songEventMu.Lock()
	s.songEvent = event
	s.songEventMu.Unlock()
}

// disarmSongEvent drops a reason when the rewind it described did not happen.
func (s *Station) disarmSongEvent() {
	if s == nil {
		return
	}
	s.songEventMu.Lock()
	s.songEvent = ""
	s.songEventMu.Unlock()
}

// songNotifyEvent returns the reason for the rewind happening now.
// The first rewind with no armed reason is playback start. Later ones are EOF.
func (s *Station) songNotifyEvent() PlayingEvent {
	if s == nil {
		return PlayingEventSongEOF
	}
	s.songEventMu.Lock()
	defer s.songEventMu.Unlock()
	event := s.songEvent
	s.songEvent = ""
	if event == "" {
		if s.songStarted {
			event = PlayingEventSongEOF
		} else {
			event = PlayingEventPlaybackStart
		}
	}
	s.songStarted = true
	return event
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
	s.playing.subs = make(map[chan struct{}]*playingSubscriber)
}
