package station

import "time"

// skipSongAfterIdle advances to the next song when the station has had zero
// listeners for at least the configured idle threshold. It returns false when
// the skip is disabled, the quiet period is too short, or no replacement song
// is ready. Call it before the returning listener resumes the playhead so the
// rewind lands on the next song while playback is still paused.
func (s *Station) skipSongAfterIdle() bool {
	if s == nil || s.Playhead == nil || s.Queue == nil {
		return false
	}
	// Nothing is loaded yet; the queue worker will start a song on its own.
	// Leave the idle window in place so a later song can still be skipped.
	if !s.Queue.HasCurrentSong() {
		return false
	}
	elapsed, due := s.Playhead.TakeIdleSkip()
	// A short quiet period, or a station that did not opt in, resumes in place.
	if !due {
		return false
	}

	from := songPath(s.Queue.Current())
	if s.Logger != nil {
		s.Logger.Info("skipping paused song after idle",
			"idle", elapsed.Round(time.Second).String(),
			"song", from,
		)
	}
	before := s.Playhead.Snapshot().SongEpoch
	advanced := s.advanceAfterSong(from, PlayingEventSongIdleSkip)
	// Rewind bumps the epoch even when the filler could not replace the next slot.
	if s.Playhead.Snapshot().SongEpoch != before {
		advanced = true
	}
	if !advanced {
		return false
	}
	// Drop leftover frames from the song that sat paused so the new listener
	// does not start in the middle of it.
	s.clearIdleBursts()
	return true
}

// clearIdleBursts drops late-join replay on every mount after an idle skip.
func (s *Station) clearIdleBursts() {
	if s == nil {
		return
	}
	for _, m := range s.mounts {
		if m != nil && m.stream != nil {
			m.stream.ClearBurst()
		}
	}
	// Tests sometimes attach Stream without building mounts.
	if len(s.mounts) == 0 && s.Stream != nil {
		s.Stream.ClearBurst()
	}
}
