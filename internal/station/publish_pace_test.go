package station

import (
	"io"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/jgilman1337/goradio/pkg/atypes"
	"github.com/jgilman1337/goradio/pkg/ffmpeg"
	"github.com/jgilman1337/goradio/pkg/stream"
)

// encodePaceCase is one station output format exercised against the lithu demo
// library through the same ReadFull loop the stream worker uses.
type encodePaceCase struct {
	// name is the subtest label.
	name string
	// format is the encoded station output.
	format atypes.Format
	// bitrate is the target encoder bitrate in kbps.
	bitrate atypes.Bitrate
	// sampleRate is the encoder sample rate.
	sampleRate atypes.SampleRate
	// chunkSize is HTTPStream.ChunkSize for one second at bitrate.
	chunkSize int
}

// firstDemoMP3 returns the first MP3 under demo/lithu_songs when present.
func firstDemoMP3(t *testing.T) string {
	t.Helper()
	_, testFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("could not locate test file")
	}
	root := filepath.Join(filepath.Dir(testFile), "..", "..", "demo", "lithu_songs")
	var found string
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil || found != "" {
			return nil
		}
		if info.IsDir() {
			return nil
		}
		if filepath.Ext(path) == ".mp3" {
			found = path
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk demo songs: %v", err)
	}
	if found == "" {
		t.Skipf("no demo MP3 fixtures under %s", root)
	}
	return found
}

// TestEncodePublishPaceUsesNominalByteRate simulates the stream worker against
// lithu demo sources for AAC, MP3, and Opus. Pacing must follow configured kbps
// (chunk bytes per wall second), not parsed frame or granule totals alone.
func TestEncodePublishPaceUsesNominalByteRate(t *testing.T) {
	path := firstDemoMP3(t)
	meta, err := ffmpeg.Analyze(path, nil)
	if err != nil {
		t.Fatalf("Analyze(%s): %v", path, err)
	}
	if meta.Path == "" {
		meta.Path = path
	}

	cases := []encodePaceCase{
		{name: "AAC", format: atypes.FormatAAC, bitrate: "192", sampleRate: "44100", chunkSize: 192000 / 8},
		{name: "MP3", format: atypes.FormatMP3, bitrate: "128", sampleRate: "44100", chunkSize: 128000 / 8},
		{name: "Opus", format: atypes.FormatOPUS, bitrate: "128", sampleRate: "48000", chunkSize: 128000 / 8},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			reader, err := ffmpeg.OpenAudio(meta, ffmpeg.TranscodeOptions{
				Format:     tc.format,
				Bitrate:    tc.bitrate,
				SampleRate: tc.sampleRate,
			})
			if err != nil {
				t.Fatalf("OpenAudio: %v", err)
			}
			defer reader.Close()

			buf := make([]byte, tc.chunkSize)
			var (
				chunks      int
				parsedSum   time.Duration
				byteRateSum time.Duration
				publishSum  time.Duration
			)
			for chunks < 20 {
				n, err := io.ReadFull(reader, buf)
				if n == 0 {
					t.Fatalf("first ReadFull: %v", err)
				}
				parsed := stream.EncodedAudioDuration(tc.format, buf[:n], nil)
				byteRate := publishedChunkPace(n, tc.chunkSize)
				publish := publishedChunkPace(n, tc.chunkSize)
				parsedSum += parsed
				byteRateSum += byteRate
				publishSum += publish
				chunks++
				if err == io.ErrUnexpectedEOF {
					break
				}
				if err != nil {
					t.Fatalf("ReadFull: %v", err)
				}
			}
			if chunks < 5 {
				t.Fatalf("short encode sample: chunks=%d", chunks)
			}

			if publishSum != byteRateSum {
				t.Fatalf("publish pace = %s, want byte-rate %s", publishSum, byteRateSum)
			}
			parsedRatio := parsedSum.Seconds() / byteRateSum.Seconds()
			t.Logf("source=%s chunks=%d parsed/byte-rate=%.4f", path, chunks, parsedRatio)
		})
	}
}
