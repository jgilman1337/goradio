// Package player contains the station playback state that is shared by all
// output formats and listeners.
package player

import (
	"log/slog"
	"sync"
	"time"
)

// NilRemaining is a special value indicating that the remaining duration is unknown.
const NilRemaining time.Duration = -1

// IsNilRemaining returns true if the remaining duration is the special value -1.
func IsNilRemaining(remaining time.Duration) bool {
	return remaining == NilRemaining
}

// systemClock provides production wall-clock time.
// Playhead tracks a station's logical source position independently of any
// encoder or FFmpeg process.
//
// The position advances only while at least one listener is connected. A
// listener transition from zero to one resumes playback, and a transition
// from one to zero starts the configured idle pause timer.
type Playhead struct {
	// mu protects all mutable playhead state.
	mu sync.Mutex

	// stationID identifies the station represented by this playhead.
	stationID string
	// position is the last committed source position.
	position time.Duration
	// totalLength is the known duration of the current song.
	totalLength time.Duration
	// runningAt is when the current running interval began.
	runningAt time.Time
	// running distinguishes an active interval from a paused one.
	running bool
	// listeners is the number of active consumers of this station.
	listeners int
	// pauseAfter is the grace period before the idle pause notification.
	pauseAfter time.Duration
	// pauseTimer announces an idle pause after the grace period.
	pauseTimer *time.Timer
	// idleToken invalidates timers from previous idle periods.
	idleToken uint64

	// clock allows production time and deterministic test time to be swapped.
	clock Clock
	// logger records the final position when an idle pause occurs.
	logger *slog.Logger
	// onPause allows the station manager to react to an idle pause.
	onPause func(time.Duration)
}

// AddListener registers one listener. The first listener resumes the
// playhead and cancels any pending idle pause.
func (p *Playhead) AddListener() {
	p.mu.Lock()

	// Stop the idle timer before changing listener state. Stop may race with
	// its callback, so idleToken also invalidates that callback.
	if p.pauseTimer != nil {
		p.pauseTimer.Stop()
		p.pauseTimer = nil
	}
	p.idleToken++

	resumed := false
	if p.listeners == 0 && !p.running {
		// Only the first listener starts a new running interval. Additional
		// listeners must not reset the station's source position.
		p.runningAt = p.clock.Now()
		p.running = true
		resumed = true
	}
	p.listeners++
	listeners := p.listeners
	position := p.positionLocked()
	totalLength := p.totalLength
	remaining := p.remainingLocked(position)
	p.mu.Unlock()

	// Log after unlocking so logger implementations cannot delay or block
	// playhead state transitions.
	p.notifyListenerChange("connected", listeners, position, totalLength, remaining)
	if resumed {
		p.notifyResumed(position, totalLength, remaining)
	}
}

// ListenerCount returns the number of currently registered listeners.
func (p *Playhead) ListenerCount() int {
	p.mu.Lock()
	defer p.mu.Unlock()

	// The mutex makes the count consistent with AddListener and
	// RemoveListener when called concurrently.
	return p.listeners
}

// NewPlayhead creates a playhead with the supplied initial source position and
// idle pause grace period.
func NewPlayhead(initialPosition, pauseAfter time.Duration) *Playhead {
	// Keep the simple constructor aligned with the configurable constructor so
	// all defaulting and validation stays in one place.
	return NewPlayheadWithConfig(Config{
		InitialPosition: initialPosition,
		PauseAfter:      pauseAfter,
	})
}

// NewPlayheadWithConfig creates a playhead using config.
func NewPlayheadWithConfig(config Config) *Playhead {
	// Negative positions and grace periods do not have useful playback
	// semantics, so normalize them instead of allowing invalid state.
	if config.InitialPosition < 0 {
		config.InitialPosition = 0
	}
	if config.TotalLength < 0 {
		config.TotalLength = 0
	}
	if config.TotalLength > 0 && config.InitialPosition > config.TotalLength {
		config.InitialPosition = config.TotalLength
	}
	if config.Clock == nil {
		// Use the real clock unless a caller explicitly supplies one.
		config.Clock = systemClock{}
	}

	// A non-negative pause policy starts stopped and is started by the first
	// listener. A negative policy explicitly disables idle pausing, so the
	// station starts playing immediately even before a listener connects.
	running := config.PauseAfter < 0
	var runningAt time.Time
	if running {
		runningAt = config.Clock.Now()
	}

	return &Playhead{
		stationID:   config.StationID,
		position:    config.InitialPosition,
		totalLength: config.TotalLength,
		runningAt:   runningAt,
		running:     running,
		pauseAfter:  config.PauseAfter,
		clock:       config.Clock,
		logger:      config.Logger,
		onPause:     config.OnPause,
	}
}

// Pause immediately pauses the playhead, regardless of listener count.
// Existing listeners remain registered; a future AddListener resumes it only
// if the listener count is transitioned from zero.
func (p *Playhead) Pause() {
	p.mu.Lock()

	// Save the position while protected, then release the lock before
	// invoking external logging or callback code.
	position, paused := p.pauseLocked()
	totalLength := p.totalLength
	remaining := p.remainingLocked(position)
	p.mu.Unlock()

	// Notify the listener if the playhead was paused.
	// The position is already saved and protected by the mutex.
	if paused {
		p.notifyPaused(position, totalLength, remaining)
	}
}

// Playing reports whether the logical playhead is currently advancing.
func (p *Playhead) Playing() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	// running is the authoritative state flag; listener count alone is not
	// sufficient because Pause can be called explicitly.
	return p.running
}

// Position returns the current logical source position.
func (p *Playhead) Position() time.Duration {
	p.mu.Lock()
	defer p.mu.Unlock()

	// Calculate the current position. The running state determines whether
	// elapsed time continues from the current position.
	return p.positionLocked()
}

// Remaining returns the remaining duration of the current song.
func (p *Playhead) Remaining() time.Duration {
	p.mu.Lock()
	defer p.mu.Unlock()

	// If the total length is unknown or the position is at or beyond the total length,
	// there is no remaining duration, so the special value -1 is returned.
	if p.totalLength == 0 || p.position >= p.totalLength {
		return NilRemaining
	}

	// Calculate the remaining duration. The running state determines whether
	// elapsed time continues from the current position.
	return p.totalLength - p.positionLocked()
}

// RemoveListener unregisters one listener. Extra removals are ignored.
func (p *Playhead) RemoveListener() {
	p.mu.Lock()
	var (
		pausePosition    time.Duration
		listenerPosition time.Duration
		totalLength      time.Duration
		remaining        time.Duration
		paused           bool
		removed          bool
		listeners        int
	)
	// Always release the mutex, including on the early-return paths. The
	// notifications are intentionally sent after unlocking.
	defer func() {
		p.mu.Unlock()
		if removed {
			p.notifyListenerChange("disconnected", listeners, listenerPosition, totalLength, remaining)
		}
		if paused {
			p.notifyPaused(pausePosition, totalLength, remaining)
		}
	}()

	// If there are no listeners, there is nothing to do.
	if p.listeners == 0 {
		return
	}

	// Decrement the listener count.
	p.listeners--
	removed = true
	listeners = p.listeners
	listenerPosition = p.positionLocked()
	totalLength = p.totalLength
	remaining = p.remainingLocked(listenerPosition)
	if p.listeners != 0 {
		// The station remains active while any listener is still connected.
		return
	}

	// A negative grace period disables idle pausing. Keep the playhead
	// advancing so the station continues playing without listeners.
	if p.pauseAfter < 0 {
		return
	}

	// If the grace period is zero, pause immediately.
	if p.pauseAfter == 0 {
		// A zero grace period means the final listener pauses immediately.
		pausePosition, paused = p.pauseLocked()
		listenerPosition = pausePosition
		remaining = p.remainingLocked(listenerPosition)
		return
	}

	token := p.idleToken
	// Capture the idle generation so a stale timer cannot pause a later
	// listener session after a quick reconnect.
	p.pauseTimer = time.AfterFunc(p.pauseAfter, func() {
		p.pauseIfIdle(token)
	})
	// Freeze the logical position immediately. The timer controls when the
	// idle pause is announced, not whether time continues to advance.
	listenerPosition, _ = p.pauseLocked()
	remaining = p.remainingLocked(listenerPosition)
}

// Resume starts advancing the playhead immediately if there is a listener.
// It is safe to call repeatedly.
func (p *Playhead) Resume() {
	p.mu.Lock()

	// Only resume if there is a listener and the playhead is not already running.
	resumed := false
	if p.listeners > 0 && !p.running {
		// Resume from the committed position without changing the listener
		// count or creating a second running interval.
		p.runningAt = p.clock.Now()
		p.running = true
		resumed = true
	}

	// Calculate the current position and remaining duration.
	position := p.positionLocked()
	totalLength := p.totalLength
	remaining := p.remainingLocked(position)
	p.mu.Unlock()

	if resumed {
		p.notifyResumed(position, totalLength, remaining)
	}
}

// Rewind starts a new song at position zero and updates its total length.
//
// A zero totalLength means that the duration is unknown. Negative lengths are
// treated the same way. Rewinding preserves whether the playhead is currently
// running or paused.
func (p *Playhead) Rewind(totalLength time.Duration) {
	// Negative lengths are treated the same way as zero.
	if totalLength < 0 {
		totalLength = 0
	}

	// Protect the state during the commit.
	p.mu.Lock()

	// Commit the new position immediately. The running state determines
	// whether elapsed time continues from the new position.
	p.position = 0
	p.totalLength = totalLength
	if p.running {
		// Start measuring the new song from this instant without changing
		// listener state.
		p.runningAt = p.clock.Now()
	}
	p.mu.Unlock()

	// Log the transition after unlocking so logging cannot block playhead
	// state changes.
	p.notifyRewound(totalLength)
}

// Seek changes the logical source position. Seeking while playing preserves
// the running state, so elapsed time continues from the new position.
func (p *Playhead) Seek(position time.Duration) {
	// Clamp seeks before taking the lock so the protected state is always
	// valid, including when callers seek backwards past the source start.
	if position < 0 {
		position = 0
	}

	// Protect the state during the commit.
	p.mu.Lock()
	defer p.mu.Unlock()

	// Commit the new position immediately. The running state determines
	// whether elapsed time continues from the new position.
	p.position = position
	if p.totalLength > 0 && p.position > p.totalLength {
		p.position = p.totalLength
	}
	if p.running {
		// Reset the interval origin so elapsed time after the seek is measured
		// from the new source position.
		p.runningAt = p.clock.Now()
	}
}

// TotalLength returns the known duration of the current song. A zero value
// means that the duration is unknown.
func (p *Playhead) TotalLength() time.Duration {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.totalLength
}

// pauseIfIdle announces the current position if the same idle period is
// still active when the timer fires.
func (p *Playhead) pauseIfIdle(token uint64) {
	p.mu.Lock()
	var (
		position    time.Duration
		totalLength time.Duration
		remaining   time.Duration
		notify      bool
	)
	// Release the mutex on every return path, then notify external listeners
	// without holding the lock.
	defer func() {
		p.mu.Unlock()
		if notify {
			p.notifyPaused(position, totalLength, remaining)
		}
	}()

	if token != p.idleToken {
		// A listener reconnected and invalidated this timer.
		return
	}
	p.pauseTimer = nil
	if p.listeners == 0 {
		// The position was frozen when the last listener left. This callback
		// only announces that the configured grace period has elapsed.
		position = p.position
		totalLength = p.totalLength
		remaining = p.remainingLocked(position)
		notify = true
	}
}

// pauseLocked saves the current position and stops its running interval.
// p.mu must be held by the caller.
func (p *Playhead) pauseLocked() (time.Duration, bool) {
	if !p.running {
		// Avoid duplicate position updates and duplicate pause notifications.
		return p.position, false
	}

	// Commit only the elapsed portion of the currently running interval.
	now := p.clock.Now()
	elapsed := now.Sub(p.runningAt)
	if elapsed > 0 {
		p.position += elapsed
		if p.totalLength > 0 && p.position > p.totalLength {
			p.position = p.totalLength
		}
	}
	p.runningAt = time.Time{}
	p.running = false

	return p.position, true
}

// positionLocked calculates the current position. p.mu must be held by the
// caller.
func (p *Playhead) positionLocked() time.Duration {
	// The running state determines whether elapsed time continues from the
	// current position.
	if !p.running {
		if p.totalLength > 0 && p.position > p.totalLength {
			return p.totalLength
		}
		return p.position
	}

	// Do not mutate state for a read; calculate the uncommitted running
	// interval on demand.
	elapsed := p.clock.Now().Sub(p.runningAt)
	if elapsed <= 0 {
		return p.position
	}

	if p.totalLength > 0 && p.position+elapsed > p.totalLength {
		return p.totalLength
	}
	return p.position + elapsed
}

// remainingLocked calculates the duration left in the current song. A zero
// result indicates that the song length is unknown or has been reached.
func (p *Playhead) remainingLocked(position time.Duration) time.Duration {
	if p.totalLength == 0 || position >= p.totalLength {
		return 0
	}
	return p.totalLength - position
}
