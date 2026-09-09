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
	chunkDuration := time.Second

	var source io.ReadCloser
	var currentPath string
	var published bool
	var opusHeaders *stream.OpusPreamble

	defer func() {
		if source != nil {
			source.Close()
		}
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
			s.skipUnplayable(nil, opusHeaders, false, errors.New("empty audio path"))
			source = nil
			currentPath = ""
			published = false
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

			audio, err := ffmpeg.OpenAudio(song, ffmpeg.TranscodeOptions{
				Format:     s.Manifest.AudioStream.Format,
				Bitrate:    s.Manifest.AudioStream.Bitrate,
				SampleRate: s.Manifest.AudioStream.SampleRate,
			})
			if err != nil {
				// Unreadable source; mark failed and try the next queue item.
				s.skipUnplayable(nil, opusHeaders, false, err)
				currentPath = ""
				published = false
				continue
			}

			if s.Manifest.AudioStream.Format == atypes.FormatOPUS {
				// Replay OpusHead/OpusTags for late Icecast-style joiners.
				if opusHeaders == nil {
					opusHeaders = stream.NewOpusPreamble()
				} else {
					opusHeaders.Reset()
				}
			} else {
				// MP3 and AAC have no OpusTags. ID3v2 is the in-band tag
				// those players understand; inject it at each song start.
				s.Stream.SetPreamble(stream.EncodeID3v2(song, 0))
			}

			source = audio
			currentPath = path
			published = false
			s.Stream.SetListenSong(song)
			s.Stream.SetPlayheadMS(0)
			s.Stream.SetICY(stream.FormatICYStreamTitle(song.Artist, song.Title))
		}

		n, err := source.Read(buffer)
		if n > 0 && s.publishEncoded(buffer[:n], opusHeaders) {
			published = true
			if s.Playhead != nil {
				// Stamp late-join ID3/OpusTags with the encoder clock, not 0.
				s.Stream.SetPlayheadMS(s.Playhead.Position().Milliseconds())
			}
			time.Sleep(chunkDuration)
		}
		if err == io.EOF {
			if !published {
				s.skipUnplayable(source, opusHeaders, false, errors.New("ffmpeg produced no audio"))
			} else {
				s.finishCurrentSong(source, opusHeaders)
			}
			source = nil
			currentPath = ""
			published = false
			continue
		}
		if err != nil {
			s.skipUnplayable(source, opusHeaders, published, err)
			source = nil
			currentPath = ""
			published = false
			continue
		}
	}
}

// publishEncoded sends one encoded chunk to listeners, extracting Opus headers first.
func (s *Station) publishEncoded(chunk []byte, opusHeaders *stream.OpusPreamble) bool {
	// Opus needs Icecast-style header replay; FFmpeg already framed the Ogg
	// pages but only wrote OpusHead/OpusTags at the start of this encode.
	if s.Manifest.AudioStream.Format == atypes.FormatOPUS {
		if opusHeaders == nil {
			// Feed cannot collect headers without a collector for this encode.
			return false
		}
		headers, body := opusHeaders.Feed(chunk)
		if headers != nil {
			// Stamp audible length on the song-start OpusTags so Icecast
			// clients see DURATION_MS after silence trim, not file length.
			durationMS := int64(0)
			if song := s.Queue.Current(); song != nil {
				if length := song.PlayableDuration(); length > 0 {
					durationMS = length.Milliseconds()
				}
			}
			s.Stream.SetPreamble(stream.StampOpusTags(headers, -1, durationMS))
		}
		if len(body) == 0 {
			// This write was only OpusHead/OpusTags; wait for audio pages.
			return false
		}
		s.Stream.Publish(body)
		return true
	}

	s.Stream.Publish(chunk)
	return true
}

// finishCurrentSong closes the encoder and advances the queue after a full song.
func (s *Station) finishCurrentSong(source io.Closer, opusHeaders *stream.OpusPreamble) {
	if source != nil {
		source.Close()
	}
	s.publishOpusEOS(opusHeaders)
	s.advanceAfterSong()
}

// skipUnplayable marks the current song failed and tries to move to the next.
func (s *Station) skipUnplayable(source io.Closer, opusHeaders *stream.OpusPreamble, published bool, reason error) {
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
	if published {
		s.publishOpusEOS(opusHeaders)
	}
	if !s.advanceAfterSong() {
		time.Sleep(streamPollInterval)
	}
}

// publishOpusEOS writes an Ogg end-of-stream page so players finish the song cleanly.
func (s *Station) publishOpusEOS(opusHeaders *stream.OpusPreamble) {
	if s.Stream == nil || opusHeaders == nil {
		return
	}
	if eos := opusHeaders.EndOfStream(); len(eos) > 0 {
		s.Stream.Publish(eos)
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
	if err != nil && !errors.Is(err, queue.ErrNoSongs) {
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
