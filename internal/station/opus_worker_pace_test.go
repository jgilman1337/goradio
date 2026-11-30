package station

import (
	"io"
	"testing"
	"time"

	"github.com/jgilman1337/goradio/internal/player"
	"github.com/jgilman1337/goradio/pkg/atypes"
	"github.com/jgilman1337/goradio/pkg/ffmpeg"
	"github.com/jgilman1337/goradio/pkg/stream"
	"github.com/jgilman1337/goradio/test/fixture"
)

// TestOpusWorkerLoopPaceMatchesMP3 simulates runStreamWorker publish + pace.
// Listener buffers are filled at 1× decoded audio. Incomplete Opus pages that
// are not sent do not wait.
func TestOpusWorkerLoopPaceMatchesMP3(t *testing.T) {
	path := fixture.RequireMP3(t)
	meta, err := ffmpeg.Analyze(path, nil)
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	if meta.Path == "" {
		meta.Path = path
	}

	const chunkSize = 192000 / 8
	runFormat := func(format atypes.Format, usePreamble bool) (parsed time.Duration, skipped int, elapsed time.Duration) {
		sampleRate := atypes.SampleRate("44100")
		if format == atypes.FormatOPUS {
			sampleRate = atypes.SampleRate("48000")
		}
		reader, err := ffmpeg.OpenAudio(meta, ffmpeg.TranscodeOptions{
			Format:     format,
			Bitrate:    "192",
			SampleRate: sampleRate,
		})
		if err != nil {
			t.Fatalf("OpenAudio %s: %v", format, err)
		}
		defer reader.Close()

		ph := player.NewPlayheadWithConfig(player.Config{
			PublishDriven: true,
			TotalLength:   time.Hour,
		})
		ph.AddListener()
		st := &Station{Playhead: ph, stop: make(chan struct{})}
		var clock streamClock
		var preamble *stream.OpusPreamble
		if usePreamble {
			preamble = stream.NewOpusPreamble()
		}

		buf := make([]byte, chunkSize)
		publishes := 0
		start := time.Now()
		var granule uint64
		for publishes < 12 {
			n, err := io.ReadFull(reader, buf)
			if n == 0 {
				break
			}
			publishedBytes := 0
			chunkParsed := time.Duration(0)
			if usePreamble {
				headers, body := preamble.Feed(buf[:n])
				publish := body
				if headers != nil {
					publish = append(append([]byte(nil), headers...), body...)
				}
				if len(publish) == 0 {
					skipped++
				} else {
					publishedBytes = len(publish)
					chunkParsed = stream.EncodedAudioDuration(format, body, &granule)
					publishes++
				}
			} else {
				publishedBytes = n
				chunkParsed = stream.EncodedAudioDuration(format, buf[:n], nil)
				publishes++
			}
			if publishedBytes > 0 {
				parsed += chunkParsed
				st.paceAfterPublish(&clock, wirePaceAfterPublish(chunkParsed, publishedBytes, chunkSize))
			}
			if err == io.ErrUnexpectedEOF {
				break
			}
			if err != nil {
				t.Fatalf("ReadFull: %v", err)
			}
		}
		return parsed, skipped, time.Since(start)
	}

	mp3Parsed, mp3Skip, mp3Elapsed := runFormat(atypes.FormatMP3, false)
	opusParsed, opusSkip, opusElapsed := runFormat(atypes.FormatOPUS, true)

	mp3Rate := mp3Parsed.Seconds() / mp3Elapsed.Seconds()
	opusRate := opusParsed.Seconds() / opusElapsed.Seconds()
	t.Logf("MP3: parsed=%s skipped=%d elapsed=%s rate=%.3f", mp3Parsed.Round(time.Millisecond), mp3Skip, mp3Elapsed.Round(time.Millisecond), mp3Rate)
	t.Logf("Opus: parsed=%s skipped=%d elapsed=%s rate=%.3f", opusParsed.Round(time.Millisecond), opusSkip, opusElapsed.Round(time.Millisecond), opusRate)

	if opusRate < 0.90 || opusRate > 1.10 {
		t.Fatalf("Opus audible rate=%.3f, want ~1.0 (MP3=%.3f skipped=%d)", opusRate, mp3Rate, opusSkip)
	}
}
