package station

import (
	"io"
	"testing"
	"time"

	"github.com/jgilman1337/goradio/pkg/atypes"
	"github.com/jgilman1337/goradio/pkg/ffmpeg"
	"github.com/jgilman1337/goradio/pkg/stream"
	"github.com/jgilman1337/goradio/test/fixture"
)

// TestOpenAudioCBRMatchesConfiguredBitrate encodes a fixture MP3 as AAC, MP3,
// and Opus at 192 kbps and checks that listener bytes per decoded second
// match that rate. A 5% window covers muxer framing; VBR would miss it.
func TestOpenAudioCBRMatchesConfiguredBitrate(t *testing.T) {
	path := fixture.RequireMP3(t)
	meta, err := ffmpeg.Analyze(path, nil)
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	if meta.Path == "" {
		meta.Path = path
	}

	const wantKbps = 192.0
	const sampleSeconds = 15
	cases := []struct {
		name       string
		format     atypes.Format
		sampleRate atypes.SampleRate
	}{
		{name: "MP3", format: atypes.FormatMP3, sampleRate: "44100"},
		{name: "AAC", format: atypes.FormatAAC, sampleRate: "44100"},
		{name: "OPUS", format: atypes.FormatOPUS, sampleRate: "48000"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			reader, err := ffmpeg.OpenAudio(meta, ffmpeg.TranscodeOptions{
				Format:     tc.format,
				Bitrate:    "192",
				SampleRate: tc.sampleRate,
			})
			if err != nil {
				t.Fatalf("OpenAudio: %v", err)
			}
			defer reader.Close()

			chunkSize := int(wantKbps * 1000 / 8)
			buf := make([]byte, chunkSize)
			var bodyBytes int
			var parsed time.Duration
			var granule uint64
			preamble := stream.NewOpusPreamble()
			for parsed < sampleSeconds*time.Second {
				n, err := io.ReadFull(reader, buf)
				if n == 0 {
					break
				}
				payload := buf[:n]
				if tc.format == atypes.FormatOPUS {
					_, body := preamble.Feed(buf[:n])
					payload = body
				}
				bodyBytes += len(payload)
				parsed += stream.EncodedAudioDuration(tc.format, payload, &granule)
				if err == io.ErrUnexpectedEOF {
					break
				}
				if err != nil {
					t.Fatalf("ReadFull: %v", err)
				}
			}
			if parsed < 8*time.Second {
				t.Fatalf("short encode: parsed=%s bytes=%d", parsed, bodyBytes)
			}
			gotKbps := float64(bodyBytes) * 8 / parsed.Seconds() / 1000
			t.Logf("source=%s parsed=%s bytes=%d rate=%.1f kbps want=%.0f",
				path, parsed.Round(time.Millisecond), bodyBytes, gotKbps, wantKbps)
			const tol = 0.05
			if gotKbps < wantKbps*(1-tol) || gotKbps > wantKbps*(1+tol) {
				t.Fatalf("CBR %s = %.1f kbps, want %.0f±5%%", tc.format, gotKbps, wantKbps)
			}
		})
	}
}
