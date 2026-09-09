package station

import (
	"time"
)

// playheadWaitSlice is the longest the encoder sleeps before re-checking
// stop and pause so a station shutdown is not blocked on a full chunk.
const playheadWaitSlice = 25 * time.Millisecond

// streamClock is how much audible time this song has already been published.
// The playhead is the station clock; the encoder waits until that clock has
// reached emitted so /listen cannot run faster than 1×.
type streamClock struct {
	// emitted is the sum of published audio durations for this song.
	emitted time.Duration
	// granule is the last Opus page granule so the next chunk’s delta is exact.
	granule uint64
}

// reset starts a new song at audible time zero.
func (c *streamClock) reset() {
	c.emitted = 0
	c.granule = 0
}

// add records one published chunk’s audible duration.
func (c *streamClock) add(d time.Duration) {
	if d > 0 {
		c.emitted += d
	}
}

// waitUntilPlayhead blocks until the shared playhead has reached emitted
// audio. If the encoder is behind the playhead, it returns immediately so
// FFmpeg can catch up. If the playhead is paused, the outer stream worker
// already stops consuming FFmpeg. The wait is capped at TotalLength so a
// slightly long granule or frame sum cannot stall the worker at song end.
func (s *Station) waitUntilPlayhead(emitted time.Duration) {
	if s == nil || s.Playhead == nil || emitted <= 0 {
		return
	}
	target := emitted
	if total := s.Playhead.TotalLength(); total > 0 && target > total {
		target = total
	}
	waitUntilPosition(s.stop, s.Playhead.Playing, s.Playhead.Position, target)
}

// waitUntilPosition sleeps until position() is at least target, Playing is
// false, or stop is closed. It wakes in short slices so Stop is responsive.
func waitUntilPosition(stop <-chan struct{}, playing func() bool, position func() time.Duration, target time.Duration) {
	for {
		select {
		case <-stop:
			return
		default:
			// Still running; compare playhead to emitted audio next.
		}
		if playing == nil || !playing() {
			return
		}
		if position == nil || position() >= target {
			return
		}
		wait := target - position()
		if wait > playheadWaitSlice {
			wait = playheadWaitSlice
		}
		timer := time.NewTimer(wait)
		select {
		case <-stop:
			if !timer.Stop() {
				<-timer.C
			}
			return
		case <-timer.C:
			// Re-read the playhead; it may have caught up or paused.
		}
	}
}

// byteRateDuration estimates audible time from encoded size when granule or
// frame parsing found nothing. bytesPerSecond is HTTPStream.ChunkSize when
// ChunkDuration is one second.
func byteRateDuration(n, bytesPerSecond int) time.Duration {
	if n <= 0 || bytesPerSecond <= 0 {
		return 0
	}
	return time.Duration(n) * time.Second / time.Duration(bytesPerSecond)
}
