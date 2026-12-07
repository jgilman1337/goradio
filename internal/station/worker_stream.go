package station

import (
	"errors"
	"io"
	"time"

	"github.com/jgilman1337/goradio/internal/queue"
	"github.com/jgilman1337/goradio/pkg/atypes"
	"github.com/jgilman1337/goradio/pkg/ffmpeg"
	"github.com/jgilman1337/goradio/pkg/stream"
)

// streamPollInterval is how long the encoder waits when paused or between songs.
const streamPollInterval = 100 * time.Millisecond

// runStreamWorker transcodes the current song for one mount and publishes it.
func (s *Station) runStreamWorker(m *mount) {
	defer s.wg.Done()
	if m == nil || m.stream == nil || m.config == nil {
		return
	}

	httpStream := m.stream
	// One chunk buffer is reused so Publish copies bytes before the next Read.
	buffer := make([]byte, httpStream.ChunkSize())

	var source io.ReadCloser
	var currentPath string
	var published bool
	var encoderEOF bool
	var opusHeaders *stream.OpusPreamble
	var clock streamClock
	var warm encoderWarmup

	defer func() {
		if source != nil {
			source.Close()
		}
		warm.clear()
	}()

	for {
		select {
		case <-s.stop:
			return
		default:
			// Keep encoding; stop is checked every chunk, not only on sleep.
		}

		// Idle mounts must not encode while another mount is the live clock.
		// During PauseAfter reconnects the playhead is still running: keep
		// FFmpeg open and keep publishing into the burst buffer so the next
		// /listen gets audio frames, not a headers-only body that browsers
		// treat as a finished file.
		if httpStream.ClientCount() == 0 {
			liveDriver := s.liveClockDriverName()
			stationPlaying := s.Playhead != nil && s.Playhead.Playing()
			if source != nil && (!stationPlaying || (liveDriver != "" && liveDriver != m.name)) {
				stopEncoder(source, httpStream)
				source = nil
				currentPath = ""
				published = false
				encoderEOF = false
				clock.reset()
				warm.clear()
			}
			// Idle mounts must not encode. Only the clock owner may keep
			// FFmpeg running with zero listeners, and only while PauseAfter
			// still has the playhead running, so reconnects get real frames.
			keepBurst := stationPlaying && s.clockDriverName() == m.name
			if source == nil && !keepBurst {
				time.Sleep(streamPollInterval)
				continue
			}
		}

		// Do not consume FFmpeg while the shared playhead is paused.
		if !s.Playhead.Playing() {
			httpStream.ClearBurst()
			time.Sleep(streamPollInterval)
			continue
		}

		song := s.Queue.Current()
		if song == nil {
			// Nothing loaded yet; wait for the queue worker.
			time.Sleep(streamPollInterval)
			continue
		}
		// Prefer the resolved filesystem path; filename is the fallback.
		path := song.Path
		if path == "" {
			path = song.Filename
		}
		if path == "" {
			// Analyze never resolved a file; skip so the queue can advance.
			if s.drivesPlayhead(m) {
				s.skipUnplayable(nil, errors.New("empty audio path"), path)
			}
			stopEncoder(source, httpStream)
			source = nil
			currentPath = ""
			published = false
			encoderEOF = false
			clock.reset()
			continue
		}

		if encoderEOF && path == currentPath {
			httpStream.ClearBurst()
			time.Sleep(streamPollInterval)
			continue
		}

		if path != currentPath {
			if source != nil {
				// Close the previous encode before opening the next song.
				stopEncoder(source, httpStream)
				source = nil
			}

			startOffset := time.Duration(0)
			if s.Playhead != nil {
				startOffset = s.Playhead.CommittedPosition()
				if startOffset < 0 {
					startOffset = 0
				}
			}
			if playable := song.PlayableDuration(); playable > 0 && startOffset >= playable {
				httpStream.ClearBurst()
				time.Sleep(streamPollInterval)
				continue
			}

			audio, err := s.openSongEncoder(&warm, m, song, path, startOffset)
			if err != nil {
				if s.drivesPlayhead(m) {
					s.skipUnplayable(nil, err, path)
				} else {
					time.Sleep(streamPollInterval)
				}
				stopEncoder(source, httpStream)
				source = nil
				currentPath = ""
				published = false
				encoderEOF = false
				clock.reset()
				continue
			}

			if m.config.Format == atypes.FormatOPUS {
				// Replay OpusHead/OpusTags for late Icecast-style joiners.
				if opusHeaders == nil {
					opusHeaders = stream.NewOpusPreamble()
				} else {
					opusHeaders.Reset()
				}
			} else if m.config.Format == atypes.FormatMP3 {
				// MP3 has no OpusTags. ID3v2 is the in-band tag those
				// players understand; inject it at each song start.
				// Live tags omit TLEN so HTML5 does not end the Icecast body.
				httpStream.SetPreamble(stream.EncodeID3v2Live(song, 0))
			} else {
				// ADTS AAC consumers expect an ADTS sync word at byte zero
				// and reject a leading ID3 tag. AAC metadata remains available
				// through ICY and the now-playing API.
				httpStream.SetPreamble(nil)
			}

			source = audio
			currentPath = path
			published = false
			encoderEOF = false
			clock.reset()
			if httpStream.ClientCount() == 0 {
				httpStream.FlushClientQueues()
			}
			// Queue.Play rewinds before FFmpeg opens the next encode. Only the
			// clock owner re-anchors at zero, and only when this encode starts
			// at the audible beginning so a late-joining mount cannot rewind
			// a playhead another mount is already driving.
			if s.drivesPlayhead(m) && startOffset == 0 && s.Playhead != nil {
				s.Playhead.Seek(0)
			}
			httpStream.SetListenSong(song)
			if s.Playhead != nil {
				httpStream.SetPlayheadMS(s.Playhead.CommittedPosition().Milliseconds())
			} else {
				httpStream.SetPlayheadMS(0)
			}
			httpStream.SetICY(stream.FormatICYMetadata(song, 0, true))
		}

		// FFmpeg encodes as fast as the CPU allows. After a chunk reaches
		// listeners, wait the audible duration of those bytes so the decoder
		// is fed at 1×. Configured kbps is the encoder target; Ogg-Opus
		// container overhead is extra listener bytes in the same wall second.
		// playhead_clock_rate scales that wait. Unpublished reads do not wait.
		n, err := io.ReadFull(source, buffer)
		if n > 0 {
			ok, parsed, publishedBytes := s.publishEncoded(m, buffer[:n], opusHeaders, &clock)
			if ok && publishedBytes > 0 {
				wirePace := wirePaceAfterPublish(parsed, publishedBytes, httpStream.ChunkSize())
				wirePace = scaleWirePace(wirePace, m.playheadClockRate())
				published = true
				if parsed > 0 {
					if s.drivesPlayhead(m) && s.Playhead != nil {
						s.Playhead.AdvancePublished(parsed, wirePace)
						httpStream.SetPlayheadMS(s.Playhead.CommittedPosition().Milliseconds())
					} else if s.Playhead != nil {
						httpStream.SetPlayheadMS(s.Playhead.CommittedPosition().Milliseconds())
					}
					clock.add(parsed)
				}
				if s.drivesPlayhead(m) {
					s.paceAfterPublish(&clock, wirePace)
				} else {
					s.waitUntilPlayhead(clock.emitted)
				}
			}
		}
		if err == io.EOF || errors.Is(err, io.ErrUnexpectedEOF) {
			if !published {
				if s.drivesPlayhead(m) {
					s.skipUnplayable(source, errors.New("ffmpeg produced no audio"), currentPath)
					httpStream.ClearBurst()
					source = nil
					currentPath = ""
					published = false
					encoderEOF = false
					clock.reset()
				} else {
					stopEncoder(source, httpStream)
					source = nil
					encoderEOF = true
				}
			} else if s.drivesPlayhead(m) {
				// Finish only after the encoder EOF so trailing frames are not
				// dropped when the playhead reaches TotalLength first. Opus song
				// boundaries use a new BOS page on the same HTTP body; EOS would
				// stop HTML5 and other continuous listeners between tracks.
				s.finishCurrentSong(source, currentPath)
				httpStream.ClearBurst()
				source = nil
				currentPath = ""
				published = false
				encoderEOF = false
				clock.reset()
			} else {
				stopEncoder(source, httpStream)
				source = nil
				encoderEOF = true
			}
			continue
		}
		if err != nil {
			if s.drivesPlayhead(m) {
				s.skipUnplayable(source, err, currentPath)
				httpStream.ClearBurst()
				source = nil
				currentPath = ""
				published = false
				encoderEOF = false
				clock.reset()
			} else {
				stopEncoder(source, httpStream)
				source = nil
				encoderEOF = true
				time.Sleep(streamPollInterval)
			}
			continue
		}

		s.maybeWarmNextEncoder(&warm, m, currentPath)
	}
}

// publishEncoded sends one encoded chunk to this mount, extracting Opus headers first.
// It returns whether any audio was published, the parsed audible duration of that
// body, and how many encoded bytes reached listeners for wire-rate pacing.
func (s *Station) publishEncoded(m *mount, chunk []byte, opusHeaders *stream.OpusPreamble, clock *streamClock) (bool, time.Duration, int) {
	if m == nil || m.config == nil || m.stream == nil {
		return false, 0, 0
	}
	format := m.config.Format
	httpStream := m.stream
	// Opus needs Icecast-style header replay; FFmpeg already framed the Ogg
	// pages but only wrote OpusHead/OpusTags at the start of this encode.
	if format == atypes.FormatOPUS {
		if opusHeaders == nil {
			return false, 0, 0
		}
		headers, body := opusHeaders.Feed(chunk)
		publish := body
		if headers != nil {
			stamped := headers
			song := s.Queue.Current()
			if song != nil {
				metadata := stream.NewListenerMetadata(song, -1)
				stamped = stream.StampOpusMetadata(headers, metadata, true)
			}
			// Late joiners read headers from SetPreamble; connected listeners
			// need OpusHead/OpusTags in-band at each song boundary (no EOS).
			httpStream.SetPreamble(stamped)
			publish = append(append([]byte(nil), stamped...), body...)
		}
		if len(publish) == 0 {
			return false, 0, 0
		}
		httpStream.Publish(publish)
		if clock != nil {
			return true, clock.publishedDuration(format, body), len(publish)
		}
		return true, stream.EncodedAudioDuration(format, body, nil), len(publish)
	}

	httpStream.Publish(chunk)
	if clock != nil {
		return true, clock.publishedDuration(format, chunk), len(chunk)
	}
	return true, stream.EncodedAudioDuration(format, chunk, nil), len(chunk)
}

// finishCurrentSong closes the encoder and advances the queue after a full song.
func (s *Station) finishCurrentSong(source io.Closer, fromPath string) {
	if source != nil {
		source.Close()
	}
	s.advanceAfterSong(fromPath, PlayingEventSongEOF)
}

// skipUnplayable marks the current song failed and tries to move to the next.
func (s *Station) skipUnplayable(source io.Closer, reason error, fromPath string) {
	if source != nil {
		source.Close()
	}
	s.advanceMu.Lock()
	if fromPath != "" {
		current := songPath(s.Queue.Current())
		if current != "" && current != fromPath {
			s.advanceMu.Unlock()
			return
		}
	}
	song := s.Queue.MarkCurrentFailed()
	s.advanceMu.Unlock()
	logger := s.Logger.With("worker", "stream")
	if song != nil {
		logger.Warn("song failed to play", "path", songPath(song), "title", song.Title, "error", reason)
	} else {
		logger.Warn("song failed to play", "error", reason)
	}
	if !s.advanceAfterSong(fromPath, PlayingEventSongUnplayable) {
		time.Sleep(streamPollInterval)
	}
}

// advanceAfterSong moves the queue after encode end or a skip.
// event is the listener hook for the rewind. It is discarded when the
// playhead does not actually start a new song.
func (s *Station) advanceAfterSong(fromPath string, event PlayingEvent) bool {
	s.advanceMu.Lock()
	defer s.advanceMu.Unlock()

	logger := s.Logger.With("worker", "stream")
	if fromPath != "" {
		current := songPath(s.Queue.Current())
		if current != "" && current != fromPath {
			return true
		}
	}
	before := uint64(0)
	if s.Playhead != nil {
		before = s.Playhead.Snapshot().SongEpoch
	}
	s.armSongEvent(event)
	advanced, err := s.Queue.AdvanceAtSongEnd(s.Playhead)
	rewound := s.Playhead != nil && s.Playhead.Snapshot().SongEpoch != before
	if !rewound {
		// The armed reason belongs to a rewind that did not happen.
		s.disarmSongEvent()
	}
	if errors.Is(err, queue.ErrNoNextSong) {
		if retireErr := s.Queue.RetireCurrentToPrev(); retireErr != nil {
			logger.Error("failed to move song to previous queue", "error", retireErr)
		}
		s.NotifyPlayingEvent(PlayingEventPlaybackStop)
		s.NotifyFillNext()
		return false
	}
	if err != nil && !errors.Is(err, queue.ErrNoSongs) && !errors.Is(err, queue.ErrTooFewSongs) {
		logger.Error("failed to advance queue", "error", err)
		return false
	}
	if advanced {
		logger.Info("now playing", "song", s.Queue.CurrentSongPath())
		if s.plugins != nil {
			s.plugins.NoteCurrent(s.Queue.Current())
		}
		s.NotifyFillNext()
	}
	return advanced
}

// songPath returns the filesystem path used in stream-worker logs.
func songPath(song *ffmpeg.Metadata) string {
	if song == nil {
		return ""
	}
	if song.Path != "" {
		return song.Path
	}
	return song.Filename
}

// stopEncoder closes FFmpeg and drops late-join replay so MP3, AAC, and
// Opus /listen bodies cannot start with a leftover fragment.
func stopEncoder(source io.Closer, httpStream *stream.HTTPStream) {
	if source != nil {
		_ = source.Close()
	}
	if httpStream != nil {
		httpStream.ClearBurst()
	}
}
