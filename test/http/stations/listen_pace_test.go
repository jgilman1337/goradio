package stations_test

import (
	"io"
	"net/http"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/jgilman1337/goradio/pkg/atypes"
	"github.com/jgilman1337/goradio/pkg/stream"
)

const (
	// defaultListenURL is the lithu demo stream used when GORADIO_LISTEN_URL
	// is unset.
	defaultListenURL = "http://127.0.0.1:9999/stations/lithu/listen"
	// defaultListenBitrateKbps is the lithu demo nominal bitrate when
	// GORADIO_LISTEN_BITRATE_KBPS is unset.
	defaultListenBitrateKbps = 192
)

// listenURL returns the integration listen endpoint from GORADIO_LISTEN_URL
// or the lithu demo default.
func listenURL() string {
	if v := os.Getenv("GORADIO_LISTEN_URL"); v != "" {
		return v
	}
	return defaultListenURL
}

// listenBytesPerSecond returns one second of encoded audio at the configured
// nominal kbps (decimal kilobits, matching HTTPStream.ChunkSize).
func listenBytesPerSecond() int {
	kbps := defaultListenBitrateKbps
	if v := os.Getenv("GORADIO_LISTEN_BITRATE_KBPS"); v != "" {
		if parsed, err := strconv.Atoi(v); err == nil && parsed > 0 {
			kbps = parsed
		}
	}
	return kbps * 1000 / 8
}

// listenFormat returns the encoded format to use when parsing live audio
// duration. GORADIO_LISTEN_FORMAT may be AAC, MP3, or OPUS.
func listenFormat() atypes.Format {
	switch os.Getenv("GORADIO_LISTEN_FORMAT") {
	case "MP3", "mp3":
		return atypes.FormatMP3
	case "OPUS", "opus":
		return atypes.FormatOPUS
	default:
		return atypes.FormatAAC
	}
}

// openListen connects to the configured /listen endpoint with ICY metadata
// enabled. It skips the test when the server is unreachable.
func openListen(t *testing.T) (*http.Response, int) {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, listenURL(), nil)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	req.Header.Set("Icy-MetaData", "1")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Skipf("listen endpoint unavailable (%s): %v", listenURL(), err)
	}
	metaInt := stream.DefaultIcyMetaInt
	if v := resp.Header.Get("Icy-Metaint"); v != "" {
		if parsed, err := strconv.Atoi(v); err == nil && parsed > 0 {
			metaInt = parsed
		}
	}
	return resp, metaInt
}

// TestListenWireRateNearNominalBitrate reads a live /listen body for a short
// window and checks demuxed audio throughput stays near the configured kbps
// byte rate for any output format.
func TestListenWireRateNearNominalBitrate(t *testing.T) {
	if os.Getenv("GORADIO_LISTEN_PACE") == "0" {
		t.Skip("set GORADIO_LISTEN_PACE=1 to run live listen pacing checks")
	}

	resp, metaInt := openListen(t)
	defer resp.Body.Close()

	bytesPerSecond := listenBytesPerSecond()
	const sampleWindow = 20 * time.Second
	audio := make([]byte, 0, bytesPerSecond*32)
	buf := make([]byte, 32*1024)
	start := time.Now()
	priorAudio := 0
	wireBytes := 0
	metaBlocks := 0

	for time.Since(start) < sampleWindow {
		n, err := resp.Body.Read(buf)
		if n > 0 {
			wireBytes += n
			chunk, blocks := stripICYAudio(buf[:n], metaInt, priorAudio)
			metaBlocks += blocks
			priorAudio = (priorAudio + len(chunk)) % metaInt
			audio = append(audio, chunk...)
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("read listen body: %v", err)
		}
	}
	elapsed := time.Since(start)
	if len(audio) < bytesPerSecond*5 {
		t.Fatalf("short sample: audioBytes=%d elapsed=%s", len(audio), elapsed)
	}

	rate := float64(len(audio)) / elapsed.Seconds()
	t.Logf("listen=%s format=%s elapsed=%s wireBytes=%d audioBytes=%d metaBlocks=%d audio/sec=%.0f (nominal %d)",
		listenURL(), listenFormat(), elapsed.Round(time.Millisecond), wireBytes, len(audio), metaBlocks, rate, bytesPerSecond)
	if rate > float64(bytesPerSecond)*1.05 {
		t.Fatalf("audio/sec=%.0f exceeds nominal byte rate (%d) by more than 5%%", rate, bytesPerSecond)
	}
}

// TestListenParsedDurationCanUndercountByteRateOnReadFullBoundaries samples a
// live /listen body and shows frame or granule parsing on HTTP chunk
// boundaries can return less audible time than the nominal kbps byte rate.
// The stream worker paces with publishedChunkPace (bytes per wall second) for
// every format so outbound audio does not run faster than the configured
// bitrate when parsed totals under-count.
func TestListenParsedDurationCanUndercountByteRateOnReadFullBoundaries(t *testing.T) {
	if os.Getenv("GORADIO_LISTEN_PACE") == "0" {
		t.Skip("set GORADIO_LISTEN_PACE=1 to run live listen pacing checks")
	}

	resp, metaInt := openListen(t)
	defer resp.Body.Close()

	bytesPerSecond := listenBytesPerSecond()
	format := listenFormat()
	const sampleWindow = 25 * time.Second
	audio := make([]byte, 0, bytesPerSecond*40)
	buf := make([]byte, 32*1024)
	start := time.Now()
	priorAudio := 0

	for time.Since(start) < sampleWindow {
		n, err := resp.Body.Read(buf)
		if n > 0 {
			chunk, _ := stripICYAudio(buf[:n], metaInt, priorAudio)
			priorAudio = (priorAudio + len(chunk)) % metaInt
			audio = append(audio, chunk...)
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("read listen body: %v", err)
		}
	}
	if len(audio) < bytesPerSecond*10 {
		t.Fatalf("short sample: audioBytes=%d", len(audio))
	}

	var (
		chunks      int
		undercount  int
		parsedSum   time.Duration
		byteRateSum time.Duration
	)
	for len(audio) >= bytesPerSecond {
		chunk := audio[:bytesPerSecond]
		audio = audio[bytesPerSecond:]
		parsed := stream.EncodedAudioDuration(format, chunk, nil)
		byteRate := time.Second
		if parsed <= 0 {
			parsed = byteRate
		}
		if parsed+time.Millisecond < byteRate {
			undercount++
		}
		parsedSum += parsed
		byteRateSum += byteRate
		chunks++
	}

	ratio := parsedSum.Seconds() / byteRateSum.Seconds()
	t.Logf("format=%s chunks=%d undercountChunks=%d parsed/byte-rate=%.4f (worker uses nominal byte-rate pacing)",
		format, chunks, undercount, ratio)
	if ratio > 0.98 {
		t.Skipf("live sample did not under-count parsed duration (ratio %.4f); byte-rate pacing still applies to all formats", ratio)
	}
}
