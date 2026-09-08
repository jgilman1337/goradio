package station

import (
	"errors"
	"io"
	"net/http"
	"strconv"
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
			s.skipUnplayable(nil, opusHeaders, false, errors.New("empty audio path"))
			source = nil
			currentPath = ""
			published = false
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
				s.skipUnplayable(nil, opusHeaders, false, err)
				currentPath = ""
				published = false
				continue
			}

			if s.Manifest.AudioStream.Format == atypes.FormatOPUS {
				if opusHeaders == nil {
					opusHeaders = stream.NewOpusPreamble()
				} else {
					opusHeaders.Reset()
				}
			} else {
				// MP3 and AAC have no OpusTags. ID3v2 is the in-band tag
				// those players understand; inject it at each song start.
				s.Stream.SetPreamble(encodeSongID3(song))
			}

			source = audio
			currentPath = path
			published = false
			s.Stream.SetICY(stream.FormatICYStreamTitle(song.Artist, song.Title))
		}

		n, err := source.Read(buffer)
		if n > 0 && s.publishEncoded(buffer[:n], opusHeaders) {
			published = true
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

func (s *Station) finishCurrentSong(source io.Closer, opusHeaders *stream.OpusPreamble) {
	if source != nil {
		source.Close()
	}
	s.publishOpusEOS(opusHeaders)
	s.advanceAfterSong()
}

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

func (s *Station) publishOpusEOS(opusHeaders *stream.OpusPreamble) {
	if s.Stream == nil || opusHeaders == nil {
		return
	}
	if eos := opusHeaders.EndOfStream(); len(eos) > 0 {
		s.Stream.Publish(eos)
	}
}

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

func songPath(song *ffmpeg.Metadata) string {
	if song == nil {
		return ""
	}
	if song.Path != "" {
		return song.Path
	}
	return song.Filename
}

func encodeSongID3(song *ffmpeg.Metadata) []byte {
	if song == nil {
		return nil
	}
	var picture []byte
	var mime string
	if song.Artwork != nil {
		picture = song.Artwork.Data
		mime = song.Artwork.MimeType
		if mime == "" && len(picture) > 0 {
			mime = http.DetectContentType(picture)
		}
	}
	date := song.Date
	if date == "" && song.Year > 0 {
		date = strconv.Itoa(song.Year)
	}
	track := song.Track
	if track == "" && song.TrackNumber > 0 {
		track = strconv.Itoa(song.TrackNumber)
	}
	disc := song.Disc
	if disc == "" && song.DiscNumber > 0 {
		disc = strconv.Itoa(song.DiscNumber)
	}
	return stream.EncodeID3v2(stream.ID3Tag{
		Title:       song.Title,
		Artist:      song.Artist,
		Album:       song.Album,
		AlbumArtist: song.AlbumArtist,
		Composer:    song.Composer,
		Genre:       song.Genre,
		Date:        date,
		Copyright:   song.Copyright,
		Track:       track,
		Disc:        disc,
		LengthMS:    song.PlayableDuration().Milliseconds(),
		Picture:     picture,
		PictureMIME: mime,
	})
}
