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

// runStreamWorker transcodes the current song and publishes encoded chunks.
func (s *Station) runStreamWorker() {
	defer s.wg.Done()

	// One chunk buffer is reused so Publish copies bytes before the next Read.
	buffer := make([]byte, s.Stream.ChunkSize())

	var source io.ReadCloser
	var currentPath string
	var published bool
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

		// Do not consume FFmpeg while the shared playhead is paused.
		if !s.Playhead.Playing() {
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
			s.skipUnplayable(nil, errors.New("empty audio path"))
			source = nil
			currentPath = ""
			published = false
			clock.reset()
			continue
		}

		if path != currentPath {
			if source != nil {
				// Close the previous encode before opening the next song.
				source.Close()
				source = nil
			}

			if s.Manifest == nil || s.Manifest.AudioStream == nil {
				s.Logger.Error("missing audio stream configuration")
				time.Sleep(time.Second)
				continue
			}

			audio, err := s.openSongEncoder(&warm, song, path)
			if err != nil {
				// Unreadable source; mark failed and try the next queue item.
				s.skipUnplayable(nil, err)
				currentPath = ""
				published = false
				clock.reset()
				continue
			}

			if s.Manifest.AudioStream.Format == atypes.FormatOPUS {
				// Replay OpusHead/OpusTags for late Icecast-style joiners.
				if opusHeaders == nil {
					opusHeaders = stream.NewOpusPreamble()
				} else {
					opusHeaders.Reset()
				}
			} else if s.Manifest.AudioStream.Format == atypes.FormatMP3 {
				// MP3 has no OpusTags. ID3v2 is the in-band tag those
				// players understand; inject it at each song start.
				s.Stream.SetPreamble(stream.EncodeID3v2(song, 0))
			} else {
				// ADTS AAC consumers expect an ADTS sync word at byte zero
				// and reject a leading ID3 tag. AAC metadata remains available
				// through ICY and the now-playing API.
				s.Stream.SetPreamble(nil)
			}

			source = audio
			currentPath = path
			published = false
			clock.reset()
			s.Stream.FlushClientQueues()
			// Queue.Play rewinds before FFmpeg opens the next encode; the playhead
			// keeps advancing during OpenAudio, so /playing would lead the first
			// published frame until we re-anchor at zero here.
			if s.Playhead != nil {
				s.Playhead.Seek(0)
			}
			s.Stream.SetListenSong(song)
			s.Stream.SetPlayheadMS(0)
			s.Stream.SetICY(stream.FormatICYMetadata(song, 0, true))
		}

		// Fill a bitrate-sized chunk so the HTTP queue still counts ~1s
		// items. FFmpeg encodes as fast as the CPU allows; every ReadFull is
		// clocked at the configured kbps byte rate before the next read,
		// regardless of output format or whether Opus headers were peeled off.
		n, err := io.ReadFull(source, buffer)
		if n > 0 {
			ok, parsed, _ := s.publishEncoded(buffer[:n], opusHeaders, &clock)
			// Pace every encoder read at the nominal byte rate, matching MP3/AAC.
			// Opus may hold incomplete Ogg pages without publishing; skipping
			// the wait on those reads bursts audio ahead of realtime.
			wirePace := publishPaceForFormat(
				s.Manifest.AudioStream.Format,
				parsed,
				n,
				s.Stream.ChunkSize(),
			)
			wirePace = scaleWirePace(wirePace, s.playheadClockRate())
			if ok {
				published = true
				if parsed > 0 {
					if s.Playhead != nil {
						s.Playhead.AdvancePublished(parsed, wirePace)
						s.Stream.SetPlayheadMS(s.Playhead.CommittedPosition().Milliseconds())
					}
					clock.add(parsed)
				}
			}
			s.paceAfterPublish(&clock, wirePace)
		}
		if err == io.EOF || errors.Is(err, io.ErrUnexpectedEOF) {
			if !published {
				s.skipUnplayable(source, errors.New("ffmpeg produced no audio"))
			} else {
				// Finish only after the encoder EOF so trailing frames are not
				// dropped when the playhead reaches TotalLength first. Opus song
				// boundaries use a new BOS page on the same HTTP body; EOS would
				// stop HTML5 and other continuous listeners between tracks.
				s.finishCurrentSong(source)
			}
			source = nil
			currentPath = ""
			published = false
			clock.reset()
			continue
		}
		if err != nil {
			s.skipUnplayable(source, err)
			source = nil
			currentPath = ""
			published = false
			clock.reset()
			continue
		}

		s.maybeWarmNextEncoder(&warm, currentPath)
	}
}

// publishEncoded sends one encoded chunk to listeners, extracting Opus headers first.
// It returns whether any audio was published, the parsed audible duration of that
// body, and how many encoded bytes reached listeners for wire-rate pacing.
func (s *Station) publishEncoded(chunk []byte, opusHeaders *stream.OpusPreamble, clock *streamClock) (bool, time.Duration, int) {
	format := s.Manifest.AudioStream.Format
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
			s.Stream.SetPreamble(stamped)
			publish = append(append([]byte(nil), stamped...), body...)
		}
		if len(publish) == 0 {
			return false, 0, 0
		}
		s.Stream.Publish(publish)
		if clock != nil {
			return true, clock.publishedDuration(format, body), len(publish)
		}
		return true, stream.EncodedAudioDuration(format, body, nil), len(publish)
	}

	s.Stream.Publish(chunk)
	if clock != nil {
		return true, clock.publishedDuration(format, chunk), len(chunk)
	}
	return true, stream.EncodedAudioDuration(format, chunk, nil), len(chunk)
}

// finishCurrentSong closes the encoder and advances the queue after a full song.
func (s *Station) finishCurrentSong(source io.Closer) {
	if source != nil {
		source.Close()
	}
	s.advanceAfterSong()
}

// skipUnplayable marks the current song failed and tries to move to the next.
func (s *Station) skipUnplayable(source io.Closer, reason error) {
	if source != nil {
		source.Close()
	}
	song := s.Queue.MarkCurrentFailed()
	logger := s.Logger.With("worker", "stream")
	if song != nil {
		logger.Warn("song failed to play", "path", songPath(song), "title", song.Title, "error", reason)
	} else {
		logger.Warn("song failed to play", "error", reason)
	}
	if !s.advanceAfterSong() {
		time.Sleep(streamPollInterval)
	}
}

// advanceAfterSong moves the queue after encode end or a skip.
func (s *Station) advanceAfterSong() bool {
	logger := s.Logger.With("worker", "stream")
	advanced, err := s.Queue.AdvanceAtSongEnd(s.Playhead)
	if errors.Is(err, queue.ErrNoNextSong) {
		if retireErr := s.Queue.RetireCurrentToPrev(); retireErr != nil {
			logger.Error("failed to move song to previous queue", "error", retireErr)
		}
		s.NotifyPlaying()
		return false
	}
	if err != nil && !errors.Is(err, queue.ErrNoSongs) && !errors.Is(err, queue.ErrTooFewSongs) {
		logger.Error("failed to advance queue", "error", err)
		return false
	}
	if advanced {
		logger.Info("now playing", "song", s.Queue.CurrentSongPath())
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
