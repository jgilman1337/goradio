// Package player contains the station playback state that is shared by all
// output formats and listeners.
package player

import (
	"sync"
	"time"
)

// NilRemaining is a special value indicating that the remaining duration is unknown.
const NilRemaining time.Duration = -1

// Playhead tracks a station's logical source position independently of any
// encoder or FFmpeg process.
//
// The position advances only while at least one listener is connected. A
// listener transition from zero to one resumes playback, and a transition
// from one to zero starts the configured idle pause timer. When SkipAfterIdle
// is set, a return after that long with nobody listening is a signal for the
// station to start the next song before playback resumes.
type Playhead struct {
	// mu protects all mutable playhead state.
	mu sync.Mutex

	// config contains the playback settings owned by this playhead.
	config Config
	// position is the last committed source position.
	position time.Duration
	// hasSong distinguishes initial song creation from later rewinds.
	hasSong bool
	// runningAt is when the current running interval began.
	runningAt time.Time
	// running distinguishes an active interval from a paused one.
	running bool
	// listeners is the number of active consumers of this station.
	listeners int
	// absentSince is when the listener count last fell to zero, or when the
	// playhead was created already idle. It is zero while someone is connected
	// or when idle skip is disabled. The first returning listener is compared
	// against SkipAfterIdle.
	absentSince time.Time
	// pauseTimer announces an idle pause after the grace period.
	pauseTimer *time.Timer
	// idleToken invalidates timers from previous idle periods.
	idleToken uint64
	// songEpoch increments on every Rewind so clients can hard-resync.
	songEpoch uint64
	// startedAt is when position 0 of this song occurred on the playhead clock.
	// While running, Position is now minus startedAt. Pause and seek reanchor
	// it so the same formula still holds.
	startedAt time.Time
	// publishCommitted is true after the first AdvancePublished since Rewind.
	publishCommitted bool
	// lastPublished is the audible length committed by the latest publish.
	lastPublished time.Duration
	// publishInterval is how long the latest publish plays out in realtime.
	// Zero disables wire-pace interpolation between publish steps.
	publishInterval time.Duration
	// publishStartAt is when the latest publish boundary began ramping.
	publishStartAt time.Time
}

// Snapshot is a consistent view of playhead clock state. HTTP and websocket
// handlers should read this instead of calling Position, Remaining, and
// Playing separately.
type Snapshot struct {
	// Playing is true when wall-clock time is advancing the position.
	Playing bool
	// Position is the audible offset into the current song.
	Position time.Duration
	// Remaining is TotalLength minus Position.
	Remaining time.Duration
	// TotalLength is the audible length the playhead was rewound to.
	TotalLength time.Duration
	// Listeners is playhead AddListener count. HTTP /listen no longer
	// registers here; now-playing JSON uses HTTPStream.ClientCount instead.
	Listeners int
	// HasSong is true after the first Rewind.
	HasSong bool
	// SongEpoch increments on every Rewind so a client can hard-resync
	// instead of stacking interpolation error across tracks.
	SongEpoch uint64
	// StartedAt is when position 0 of this song occurred on the playhead clock.
	// While playing, position is heardNow minus StartedAt after subtracting
	// the client's playback buffer. Pause and seek reanchor this time.
	StartedAt time.Time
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
	now := config.Clock.Now()
	var runningAt time.Time
	var startedAt time.Time
	var absentSince time.Time
	if running {
		runningAt = now
		startedAt = runningAt.Add(-config.InitialPosition)
	} else if config.SkipAfterIdle > 0 {
		// Count the quiet period from creation so a station that never had a
		// listener still skips once that silence exceeds SkipAfterIdle.
		absentSince = now
	}

	return &Playhead{
		config:      config,
		position:    config.InitialPosition,
		runningAt:   runningAt,
		running:     running,
		startedAt:   startedAt,
		absentSince: absentSince,
	}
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
		p.running = true
		p.reanchorLocked()
		resumed = true
	}
	if p.listeners == 0 {
		// Someone is connected again, so the idle skip window closes.
		p.absentSince = time.Time{}
	}
	p.listeners++
	listeners := p.listeners
	position := p.positionLocked()
	totalLength := p.config.TotalLength
	remaining := p.remainingLocked(position)
	p.mu.Unlock()

	// Log after unlocking so logger implementations cannot delay or block
	// playhead state transitions.
	p.notifyListenerChange("connected", listeners, position, totalLength, remaining)
	if resumed {
		p.notifyResumed(position, totalLength, remaining)
	}
}

// IdleSkipDue reports whether the station has had zero listeners for at least
// SkipAfterIdle. elapsed is how long it has been empty. due is false when
// idle skip is disabled, a listener is connected, or the quiet period is
// still shorter than the threshold. It does not consume the window.
func (p *Playhead) IdleSkipDue() (elapsed time.Duration, due bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.idleSkipDueLocked()
}

// TakeIdleSkip reports the same condition as IdleSkipDue and, when due, clears
// the quiet period so a second mount connecting at the same time cannot skip
// again.
func (p *Playhead) TakeIdleSkip() (elapsed time.Duration, due bool) {
	p.mu.Lock()
	defer p.mu.Unlock()

	elapsed, due = p.idleSkipDueLocked()
	if due {
		// One returning audience skips once, even if two mounts connect together.
		p.absentSince = time.Time{}
	}
	return elapsed, due
}

// idleSkipDueLocked is the shared check for IdleSkipDue and TakeIdleSkip.
// p.mu must be held by the caller.
func (p *Playhead) idleSkipDueLocked() (elapsed time.Duration, due bool) {
	// A non-positive threshold means the station resumes the paused song.
	if p.config.SkipAfterIdle <= 0 || p.listeners != 0 || p.absentSince.IsZero() {
		return 0, false
	}
	elapsed = p.config.Clock.Now().Sub(p.absentSince)
	// The quiet period has to meet the configured threshold before a new
	// listener is given the next song.
	if elapsed < p.config.SkipAfterIdle {
		return elapsed, false
	}
	return elapsed, true
}

// ListenerCount returns the number of currently registered listeners.
func (p *Playhead) ListenerCount() int {
	p.mu.Lock()
	defer p.mu.Unlock()

	// The mutex makes the count consistent with AddListener and
	// RemoveListener when called concurrently.
	return p.listeners
}

// Pause immediately pauses the playhead, regardless of listener count.
// Existing listeners remain registered; a future AddListener resumes it only
// if the listener count is transitioned from zero.
func (p *Playhead) Pause() {
	p.mu.Lock()

	// Save the position while protected, then release the lock before
	// invoking external logging or callback code.
	position, paused := p.pauseLocked()
	totalLength := p.config.TotalLength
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

// CommittedPosition returns the publish boundary without wire-pace
// interpolation. Stream metadata should use this so POSITION is not reset
// to the prior chunk boundary at each publish step.
func (p *Playhead) CommittedPosition() time.Duration {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.config.TotalLength > 0 && p.position > p.config.TotalLength {
		return p.config.TotalLength
	}
	return p.position
}

// Remaining returns the remaining duration of the current song.
func (p *Playhead) Remaining() time.Duration {
	p.mu.Lock()
	defer p.mu.Unlock()

	// If the total length is unknown or the committed position is at or
	// beyond the total length, there is no remaining duration, so the
	// special value -1 is returned.
	if p.config.TotalLength == 0 || p.position >= p.config.TotalLength {
		return NilRemaining
	}

	// Calculate the remaining duration. The running state determines whether
	// elapsed time continues from the current position.
	return p.config.TotalLength - p.positionLocked()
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
	totalLength = p.config.TotalLength
	remaining = p.remainingLocked(listenerPosition)
	if p.listeners != 0 {
		// The station remains active while any listener is still connected.
		return
	}

	// A negative grace period disables idle pausing. Keep the playhead
	// advancing so the station continues playing without listeners.
	if p.config.PauseAfter < 0 {
		return
	}

	// The quiet period starts when the last listener leaves, including the
	// pause grace, so a later return can be measured against SkipAfterIdle.
	if p.config.SkipAfterIdle > 0 {
		p.absentSince = p.config.Clock.Now()
	}

	// If the grace period is zero, pause immediately.
	if p.config.PauseAfter == 0 {
		// A zero grace period means the final listener pauses immediately.
		pausePosition, paused = p.pauseLocked()
		listenerPosition = pausePosition
		remaining = p.remainingLocked(listenerPosition)
		return
	}

	token := p.idleToken
	// Capture the idle generation so a stale timer cannot pause a later
	// listener session after a quick reconnect.
	p.pauseTimer = time.AfterFunc(p.config.PauseAfter, func() {
		p.pauseIfIdle(token)
	})
	// Keep advancing during the grace period. The timer pauses the playhead
	// only after the station has been idle for the configured duration.
	listenerPosition = p.positionLocked()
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
		p.running = true
		p.reanchorLocked()
		resumed = true
	}

	// Calculate the current position and remaining duration.
	position := p.positionLocked()
	totalLength := p.config.TotalLength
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
	created := !p.hasSong

	// Commit the new position immediately. The running state determines
	// whether elapsed time continues from the new position.
	p.position = 0
	p.config.TotalLength = totalLength
	p.hasSong = true
	p.songEpoch++
	p.resetPublishRampLocked()
	p.reanchorLocked()
	p.mu.Unlock()

	// Log the transition after unlocking so logging cannot block playhead
	// state changes.
	if created {
		p.notifyCreated(totalLength)
	} else {
		p.notifyRewound(totalLength)
	}
}

// Advance moves the committed position forward by d while running. It
// clamps at TotalLength when known. Tests and manual commits use this
// without wire-pace interpolation.
func (p *Playhead) Advance(d time.Duration) {
	p.advancePublished(d, 0)
}

// AdvancePublished moves the committed position forward by d while running
// and, when wirePace is positive, ramps Position between the prior publish
// boundary and the new one over wirePace so /playing snapshots are not
// quantized to whole publish chunks.
func (p *Playhead) AdvancePublished(d, wirePace time.Duration) {
	p.advancePublished(d, wirePace)
}

// advancePublished commits one publish step and optionally starts a wire-pace
// ramp. p.mu must not be held by the caller.
func (p *Playhead) advancePublished(d, wirePace time.Duration) {
	if d <= 0 {
		return
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	if !p.running {
		return
	}

	p.position += d
	if p.config.TotalLength > 0 && p.position > p.config.TotalLength {
		p.position = p.config.TotalLength
	}
	p.lastPublished = d
	p.publishInterval = wirePace
	p.publishStartAt = p.config.Clock.Now()
	p.publishCommitted = true
	p.reanchorLocked()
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
	if p.config.TotalLength > 0 && p.position > p.config.TotalLength {
		p.position = p.config.TotalLength
	}
	p.resetPublishRampLocked()
	p.reanchorLocked()
}

// Snapshot returns position, remaining time, and listener state from one lock.
// HTTP and websocket handlers must use this instead of calling Position,
// Remaining, and Playing separately, which can tear across a rewind.
func (p *Playhead) Snapshot() Snapshot {
	p.mu.Lock()
	defer p.mu.Unlock()

	// Compute position once so Remaining uses the same instant.
	position := p.positionLocked()
	return Snapshot{
		Playing:     p.running,
		Position:    position,
		Remaining:   p.remainingLocked(position),
		TotalLength: p.config.TotalLength,
		Listeners:   p.listeners,
		HasSong:     p.hasSong,
		SongEpoch:   p.songEpoch,
		StartedAt:   p.startedAt,
	}
}

// TotalLength returns the known duration of the current song. A zero value
// means that the duration is unknown.
func (p *Playhead) TotalLength() time.Duration {
	p.mu.Lock()
	defer p.mu.Unlock()
	// Read under the same lock as Rewind and Seek so callers cannot observe
	// a length from a previous song.
	return p.config.TotalLength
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
		// Commit the elapsed grace period and stop only after the configured
		// idle duration has elapsed without a reconnect.
		position, notify = p.pauseLocked()
		totalLength = p.config.TotalLength
		remaining = p.remainingLocked(position)
	}
}

// pauseLocked saves the current position and stops its running interval.
// p.mu must be held by the caller.
func (p *Playhead) pauseLocked() (time.Duration, bool) {
	if !p.running {
		// Avoid duplicate position updates and duplicate pause notifications.
		return p.position, false
	}

	now := p.config.Clock.Now()
	if !p.config.PublishDriven {
		// Commit only the elapsed portion of the currently running interval.
		elapsed := now.Sub(p.runningAt)
		if elapsed > 0 {
			p.position += elapsed
			if p.config.TotalLength > 0 && p.position > p.config.TotalLength {
				p.position = p.config.TotalLength
			}
		}
	} else {
		// Commit the current wire-pace ramp before freezing publish-driven state.
		p.position = p.publishDrivenPositionLocked(now)
		p.resetPublishRampLocked()
	}
	p.runningAt = time.Time{}
	p.running = false
	p.startedAt = now.Add(-p.position)

	return p.position, true
}

// reanchorLocked sets startedAt so now minus startedAt equals the committed
// position. While running it also restarts the elapsed-time interval.
func (p *Playhead) reanchorLocked() {
	now := p.config.Clock.Now()
	if p.running {
		// Restart the elapsed-time interval from this instant so later
		// Position reads add only time after the reanchor.
		p.runningAt = now
	}
	p.startedAt = now.Add(-p.position)
}

// positionLocked calculates the current position. p.mu must be held by the
// caller.
func (p *Playhead) positionLocked() time.Duration {
	// The running state determines whether elapsed time continues from the
	// current position.
	if !p.running {
		if p.config.TotalLength > 0 && p.position > p.config.TotalLength {
			return p.config.TotalLength
		}
		return p.position
	}

	if p.config.PublishDriven {
		return p.publishDrivenPositionLocked(p.config.Clock.Now())
	}

	// Do not mutate state for a read; calculate the uncommitted running
	// interval on demand.
	elapsed := p.config.Clock.Now().Sub(p.runningAt)
	if elapsed <= 0 {
		return p.position
	}

	if p.config.TotalLength > 0 && p.position+elapsed > p.config.TotalLength {
		return p.config.TotalLength
	}
	return p.position + elapsed
}

// resetPublishRampLocked clears wire-pace interpolation state. p.mu must be
// held by the caller.
func (p *Playhead) resetPublishRampLocked() {
	p.publishCommitted = false
	p.lastPublished = 0
	p.publishInterval = 0
	p.publishStartAt = time.Time{}
}

// publishDrivenPositionLocked returns the publish-driven position at now,
// ramping between publish boundaries during an active wire-pace window.
// p.mu must be held by the caller.
func (p *Playhead) publishDrivenPositionLocked(now time.Time) time.Duration {
	if p.config.TotalLength > 0 && p.position > p.config.TotalLength {
		return p.config.TotalLength
	}
	if !p.publishCommitted {
		return p.position
	}
	if !p.running || p.publishInterval <= 0 {
		return p.position
	}
	elapsed := now.Sub(p.publishStartAt)
	if elapsed <= 0 {
		return p.position - p.lastPublished
	}
	if elapsed >= p.publishInterval {
		return p.position
	}
	return p.position - p.lastPublished + elapsed
}

// remainingLocked calculates the duration left in the current song. A zero
// result indicates that the song length is unknown or has been reached.
func (p *Playhead) remainingLocked(position time.Duration) time.Duration {
	// Snapshot and notifications use 0 rather than NilRemaining so JSON
	// clients can treat unknown-or-ended remaining as a non-negative duration.
	if p.config.TotalLength == 0 || position >= p.config.TotalLength {
		return 0
	}
	return p.config.TotalLength - position
}

// IsNilRemaining returns true if the remaining duration is the special value -1.
func IsNilRemaining(remaining time.Duration) bool {
	// Compare against the sentinel so callers do not hard-code -1.
	return remaining == NilRemaining
}
