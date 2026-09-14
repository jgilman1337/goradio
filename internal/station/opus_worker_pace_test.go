package station

import (
	"io"
	"testing"
	"time"

	"github.com/jgilman1337/goradio/internal/player"
	"github.com/jgilman1337/goradio/pkg/atypes"
	"github.com/jgilman1337/goradio/pkg/ffmpeg"
	"github.com/jgilman1337/goradio/pkg/stream"
)

// TestOpusWorkerLoopPaceMatchesMP3 simulates runStreamWorker publish + pace.
// After FFmpeg produces bytes, listeners are filled at the configured kbps
// wall-clock rate. Incomplete Opus pages that are not sent do not wait.
func TestOpusWorkerLoopPaceMatchesMP3(t *testing.T) {
	path := firstDemoMP3(t)
	meta, err := ffmpeg.Analyze(path, nil)
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	if meta.Path == "" {
		meta.Path = path
	}

	const chunkSize = 192000 / 8
	runFormat := func(format atypes.Format, usePreamble bool) (published int, skipped int, elapsed time.Duration) {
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
		for publishes < 12 {
			n, err := io.ReadFull(reader, buf)
			if n == 0 {
				break
			}
			publishedBytes := 0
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
					publishes++
				}
			} else {
				publishedBytes = n
				publishes++
			}
			if publishedBytes > 0 {
				published += publishedBytes
				st.paceAfterPublish(&clock, wirePaceAfterPublish(publishedBytes, chunkSize))
			}
			if err == io.ErrUnexpectedEOF {
				break
			}
			if err != nil {
				t.Fatalf("ReadFull: %v", err)
			}
		}
		return published, skipped, time.Since(start)
	}

	mp3Pub, mp3Skip, mp3Elapsed := runFormat(atypes.FormatMP3, false)
	opusPub, opusSkip, opusElapsed := runFormat(atypes.FormatOPUS, true)

	mp3Rate := float64(mp3Pub) / mp3Elapsed.Seconds()
	opusRate := float64(opusPub) / opusElapsed.Seconds()
	t.Logf("MP3: published=%d skipped=%d elapsed=%s rate=%.0f", mp3Pub, mp3Skip, mp3Elapsed.Round(time.Millisecond), mp3Rate)
	t.Logf("Opus: published=%d skipped=%d elapsed=%s rate=%.0f", opusPub, opusSkip, opusElapsed.Round(time.Millisecond), opusRate)

	const minRate = float64(chunkSize) * 0.95
	const maxRate = float64(chunkSize) * 1.05
	if opusRate < minRate || opusRate > maxRate {
		t.Fatalf("Opus rate=%.0f bytes/s, want %d±5%% (MP3=%.0f)", opusRate, chunkSize, mp3Rate)
	}
}
