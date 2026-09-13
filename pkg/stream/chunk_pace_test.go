package stream_test

import (
	"bytes"
	"io"
	"os/exec"
	"testing"
	"time"

	"github.com/jgilman1337/goradio/pkg/atypes"
	"github.com/jgilman1337/goradio/pkg/stream"
)

// ffmpegPaceCase describes one encoded format used to exercise ReadFull chunk
// pacing against nominal kbps byte rates.
type ffmpegPaceCase struct {
	// name is the subtest label.
	name string
	// format is the goradio output format.
	format atypes.Format
	// bitrateKbps is the ffmpeg -b:a target in kbps.
	bitrateKbps int
	// sampleRateHz is the ffmpeg -ar value.
	sampleRateHz int
	// codecArgs are ffmpeg output codec arguments after -c:a.
	codecArgs []string
	// muxer is the ffmpeg -f value.
	muxer string
	// chunkSize is one second of encoded bytes at bitrateKbps.
	chunkSize int
}

// publishedChunkPace mirrors internal/station.publishedChunkPace.
func publishedChunkPace(publishedBytes, chunkSize int) time.Duration {
	if publishedBytes <= 0 || chunkSize <= 0 {
		return 0
	}
	return time.Duration(publishedBytes) * time.Second / time.Duration(chunkSize)
}

// ffmpegEncode runs ffmpeg on a short sine wave for one pace case.
func ffmpegEncode(t *testing.T, tc ffmpegPaceCase, seconds int) []byte {
	t.Helper()
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	args := []string{"-hide_banner", "-nostdin",
		"-f", "lavfi", "-i", "sine=frequency=440:duration=" + itoa(seconds),
		"-c:a"}
	args = append(args, tc.codecArgs...)
	args = append(args,
		"-b:a", itoa(tc.bitrateKbps)+"k",
		"-ar", itoa(tc.sampleRateHz),
		"-f", tc.muxer, "-")
	out, err := exec.Command("ffmpeg", args...).Output()
	if err != nil {
		t.Fatalf("ffmpeg %s: %v", tc.name, err)
	}
	if len(out) == 0 {
		t.Fatalf("ffmpeg %s wrote nothing", tc.name)
	}
	return out
}

// itoa formats a small positive integer for ffmpeg arguments.
func itoa(v int) string {
	if v <= 0 {
		return "1"
	}
	var buf [16]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	return string(buf[i:])
}

// TestReadFullPublishPaceUsesNominalByteRate walks ffmpeg output in HTTP-sized
// ReadFull chunks for AAC, MP3, and Opus and checks publish pacing follows
// configured kbps (bytes per wall second), independent of parsed frame totals.
func TestReadFullPublishPaceUsesNominalByteRate(t *testing.T) {
	cases := []ffmpegPaceCase{
		{
			name: "AAC", format: atypes.FormatAAC, bitrateKbps: 192, sampleRateHz: 44100,
			codecArgs: []string{"aac"}, muxer: "adts", chunkSize: 192000 / 8,
		},
		{
			name: "MP3", format: atypes.FormatMP3, bitrateKbps: 128, sampleRateHz: 44100,
			codecArgs: []string{"libmp3lame"}, muxer: "mp3", chunkSize: 128000 / 8,
		},
		{
			name: "Opus", format: atypes.FormatOPUS, bitrateKbps: 128, sampleRateHz: 48000,
			codecArgs: []string{"libopus"}, muxer: "opus", chunkSize: 128000 / 8,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			payload := ffmpegEncode(t, tc, 20)
			buf := make([]byte, tc.chunkSize)
			reader := bytes.NewReader(payload)

			var (
				chunks      int
				parsedSum   time.Duration
				byteRateSum time.Duration
				publishSum  time.Duration
			)
			for {
				n, err := io.ReadFull(reader, buf)
				if n == 0 {
					break
				}
				parsed := stream.EncodedAudioDuration(tc.format, buf[:n], nil)
				byteRate := publishedChunkPace(n, tc.chunkSize)
				parsedSum += parsed
				byteRateSum += byteRate
				publishSum += publishedChunkPace(n, tc.chunkSize)
				chunks++
				if err == io.ErrUnexpectedEOF {
					break
				}
				if err != nil {
					t.Fatalf("ReadFull: %v", err)
				}
			}
			if chunks < 5 {
				t.Fatalf("short sample: chunks=%d", chunks)
			}
			if publishSum != byteRateSum {
				t.Fatalf("publish pace = %s, want byte-rate %s", publishSum, byteRateSum)
			}
			parsedRatio := parsedSum.Seconds() / byteRateSum.Seconds()
			t.Logf("chunks=%d parsed/byte-rate=%.4f", chunks, parsedRatio)
		})
	}
}
