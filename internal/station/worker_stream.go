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

const streamPollInterval = 100 * time.Millisecond

func (s *Station) runStreamWorker() {
	defer s.wg.Done()

	buffer := make([]byte, s.Stream.ChunkSize())
	chunkDuration := time.Second

	var source io.ReadCloser
	var currentPath string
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
		}

		if !s.Playhead.Playing() {
			time.Sleep(streamPollInterval)
			continue
		}

		song := s.Queue.Current()
		if song == nil {
			time.Sleep(streamPollInterval)
			continue
		}
		path := song.Path
		if path == "" {
			path = song.Filename
		}
		if path == "" {
			time.Sleep(streamPollInterval)
			continue
		}

		if path != currentPath {
			if source != nil {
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
				s.Logger.Error("failed to open song", "path", path, "error", err)
				time.Sleep(time.Second)
				continue
			}

			if s.Manifest.AudioStream.Format == atypes.FormatOPUS {
				if opusHeaders == nil {
					opusHeaders = stream.NewOpusPreamble()
				} else {
					opusHeaders.Reset()
				}
			}

			source = audio
			currentPath = path
		}

		n, err := source.Read(buffer)
		if n > 0 && s.publishEncoded(buffer[:n], opusHeaders) {
			time.Sleep(chunkDuration)
		}
		if err == io.EOF {
			s.finishCurrentSong(source)
			source = nil
			currentPath = ""
			continue
		}
		if err != nil {
			s.Logger.Error("failed to read song", "path", currentPath, "error", err)
			time.Sleep(time.Second)
			continue
		}
	}
}

func (s *Station) publishEncoded(chunk []byte, opusHeaders *stream.OpusPreamble) bool {
	// Opus needs Icecast-style header replay; FFmpeg already framed the Ogg
	// pages but only wrote OpusHead/OpusTags at the start of this encode.
	if s.Manifest.AudioStream.Format == atypes.FormatOPUS {
		if opusHeaders == nil {
			return false
		}
		headers, body := opusHeaders.Feed(chunk)
		if headers != nil {
			s.Stream.SetPreamble(headers)
		}
		if len(body) == 0 {
			return false
		}
		s.Stream.Publish(body)
		return true
	}

	s.Stream.Publish(chunk)
	return true
}

func (s *Station) finishCurrentSong(source io.Closer) {
	if source != nil {
		source.Close()
	}

	logger := s.Logger.With("worker", "stream")
	advanced, err := s.Queue.AdvanceAtSongEnd(s.Playhead)
	if err != nil && !errors.Is(err, queue.ErrNoSongs) && !errors.Is(err, queue.ErrNoNextSong) {
		logger.Error("failed to advance queue", "error", err)
		return
	}
	if advanced {
		logger.Info("now playing", "song", s.Queue.CurrentSongPath())
	}
}
