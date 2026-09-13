package station

import (
	"time"
)

// playheadWaitSlice is the longest the encoder sleeps before re-checking
// stop and pause so a station shutdown is not blocked on a full chunk.
const playheadWaitSlice = 25 * time.Millisecond

// streamClock is how much audible time this song has already been published.
// The playhead is the station clock. waitForRealTimePace keeps outbound audio
// at 1× even when the encoder is behind and would otherwise burst to catch up.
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
// audio. The wait is capped at TotalLength so a slightly long granule or
// frame sum cannot stall the worker at song end.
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

// waitForRealTimePace blocks until the playhead has advanced by chunkDuration
// since this call started. The stream worker uses this after each Publish so
// listeners receive about one second of audio per second of wall time even
// when FFmpeg is behind the playhead and would otherwise burst several seconds
// of audio into browser buffers within a few milliseconds.
func (s *Station) waitForRealTimePace(chunkDuration time.Duration) {
	if s == nil || s.Playhead == nil || chunkDuration <= 0 {
		return
	}
	start := s.Playhead.Position()
	waitUntilPosition(s.stop, s.Playhead.Playing, func() time.Duration {
		if s.Playhead == nil {
			return chunkDuration
		}
		advanced := s.Playhead.Position() - start
		if advanced < 0 {
			return 0
		}
		return advanced
	}, chunkDuration)
}

// waitPublishedPace sleeps for chunkDuration while the playhead is running.
// Publish-driven playheads already moved forward through Advance; this keeps
// outbound audio at about one second per wall second without coupling sleep
// to a wall-clock playhead that can run ahead during encoder gaps.
func (s *Station) waitPublishedPace(chunkDuration time.Duration) {
	if s == nil || chunkDuration <= 0 {
		return
	}
	deadline := time.Now().Add(chunkDuration)
	for {
		select {
		case <-s.stop:
			return
		default:
			// Still running; compare the deadline on the next iteration.
		}
		if s.Playhead == nil || !s.Playhead.Playing() {
			return
		}
		remaining := time.Until(deadline)
		if remaining <= 0 {
			return
		}
		wait := remaining
		if wait > playheadWaitSlice {
			wait = playheadWaitSlice
		}
		timer := time.NewTimer(wait)
		select {
		case <-s.stop:
			if !timer.Stop() {
				<-timer.C
			}
			return
		case <-timer.C:
			// Re-check pause and stop before the next slice.
		}
	}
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

// publishedChunkPace is the wall-clock time represented by publishedBytes at
// the stream nominal byte rate. HTTPStream.ChunkSize is one second of encoded
// audio at the configured kbps, so a station publishing at X kbps delivers about
// X kilobits per second of wall time (X/8 kilobytes per second). Pacing uses
// this byte rate for every output format (AAC, MP3, Opus); parsed frame or
// granule totals can disagree when FFmpeg output is split on ReadFull
// boundaries and must not run the outbound stream faster than the configured
// bitrate.
func publishedChunkPace(publishedBytes, chunkSize int) time.Duration {
	return byteRateDuration(publishedBytes, chunkSize)
}
