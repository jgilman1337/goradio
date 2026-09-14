package station

import (
	"time"

	"github.com/jgilman1337/goradio/pkg/atypes"
	"github.com/jgilman1337/goradio/pkg/stream"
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
	// adtsCarry tracks partial AAC frames across ReadFull chunk boundaries.
	adtsCarry stream.ADTSCarry
	// mp3Carry tracks partial MPEG frames across ReadFull chunk boundaries.
	mp3Carry stream.MP3Carry
	// nextPublishDeadline is the wall time when the next publish slot opens.
	// It advances by each chunk’s byte-rate pace so FFmpeg read time is not
	// stacked on top of the sleep.
	nextPublishDeadline time.Time
}

// reset starts a new song at audible time zero.
func (c *streamClock) reset() {
	c.emitted = 0
	c.granule = 0
	c.adtsCarry.Reset()
	c.mp3Carry.Reset()
	c.nextPublishDeadline = time.Time{}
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
	s.waitUntilWallTime(time.Now().Add(chunkDuration))
}

// paceAfterPublish blocks until the next nominal publish slot for chunkPace.
// The deadline advances on a fixed byte-rate schedule so time spent in FFmpeg
// reads before Publish is not added on top of the sleep.
func (s *Station) paceAfterPublish(clock *streamClock, chunkPace time.Duration) {
	if s == nil || clock == nil || chunkPace <= 0 {
		return
	}
	now := time.Now()
	if clock.nextPublishDeadline.IsZero() {
		clock.nextPublishDeadline = now
	}
	clock.nextPublishDeadline = clock.nextPublishDeadline.Add(chunkPace)
	s.waitUntilWallTime(clock.nextPublishDeadline)
}

// waitUntilWallTime sleeps until deadline while the playhead is running.
func (s *Station) waitUntilWallTime(deadline time.Time) {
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

// publishedChunkPace is the wall-clock slot for publishedBytes at the
// configured stream bitrate. HTTPStream.ChunkSize is one second of encoded
// audio at X kbps (X/8 kilobytes), so 192 kbps waits one second per 24000
// bytes sent to listeners. playhead_clock_rate scales this wait.
func publishedChunkPace(publishedBytes, chunkSize int) time.Duration {
	return byteRateDuration(publishedBytes, chunkSize)
}

// publishedDuration returns the audible length represented by one encoded
// publish, including format-specific carry-over across ReadFull boundaries.
func (c *streamClock) publishedDuration(format atypes.Format, encoded []byte) time.Duration {
	switch format {
	case atypes.FormatAAC:
		return c.adtsCarry.Duration(encoded)
	case atypes.FormatMP3:
		return c.mp3Carry.Duration(encoded)
	case atypes.FormatOPUS:
		return stream.EncodedAudioDuration(format, encoded, &c.granule)
	default:
		return stream.EncodedAudioDuration(format, encoded, nil)
	}
}

// publishPace is the wall-clock wait after sending publishedBytes at the
// configured kbps. Used when a publish has no parsed timestamps.
func publishPace(publishedBytes, chunkSize int) time.Duration {
	return publishedChunkPace(publishedBytes, chunkSize)
}

// wirePaceAfterPublish is the wall-clock slot after FFmpeg bytes reach
// listeners. Parsed granule or frame duration is one second of decode time,
// which fills client buffers at 1× even when Ogg-Opus container bytes exceed
// b:a. Byte-rate is the fallback for header-only publishes.
func wirePaceAfterPublish(parsed time.Duration, publishedBytes, chunkSize int) time.Duration {
	if parsed > 0 {
		return parsed
	}
	return publishPace(publishedBytes, chunkSize)
}

// publishPaceForFormat returns wire pacing for one successful publish.
// Every format waits parsed audible time when timestamps exist.
func publishPaceForFormat(_ atypes.Format, parsed time.Duration, publishedBytes, chunkSize int) time.Duration {
	return wirePaceAfterPublish(parsed, publishedBytes, chunkSize)
}

// scaleWirePace applies playhead_clock_rate to a nominal kbps wait.
// Values above 1 send more kilobits per wall second; values below 1 send fewer.
func scaleWirePace(pace time.Duration, clockRate float64) time.Duration {
	if pace <= 0 {
		return pace
	}
	if clockRate <= 0 || clockRate == defaultPlayheadClockRate {
		return pace
	}
	return time.Duration(float64(pace) / clockRate)
}

// playheadClockRate returns the default mount's publish pacing scale.
func (s *Station) playheadClockRate() float64 {
	if s == nil || s.Manifest == nil {
		return defaultPlayheadClockRate
	}
	if stream := s.Manifest.DefaultAudioStream(); stream != nil && stream.PlayheadClockRate > 0 {
		return stream.PlayheadClockRate
	}
	return defaultPlayheadClockRate
}
