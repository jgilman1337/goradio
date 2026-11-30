package ffmpeg

import (
	"fmt"
	"io"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jgilman1337/goradio/pkg/atypes"
	ffmpeggo "github.com/warmans/ffmpeg-go/v2"
)

// TranscodeOptions configures the encoded station stream.
type TranscodeOptions struct {
	// Format is the station output codec and muxer.
	Format atypes.Format
	// Bitrate is the target audio bitrate in kilobits per second.
	Bitrate atypes.Bitrate
	// SampleRate is the requested output sample rate in hertz.
	SampleRate atypes.SampleRate
	// StartOffset skips this much of the heard window after PlaybackBounds.
	// Late-joining mounts use the shared playhead position so they hear the
	// same song as mounts that were already encoding. Metadata.PlaybackSpeed
	// turns this heard offset back into source time.
	StartOffset time.Duration
}

// audioReader wraps a running FFmpeg process so callers can read encoded
// audio and stop the encoder with Close.
type audioReader struct {
	// cmd is the compiled FFmpeg process.
	cmd *exec.Cmd
	// stdout is the encoder's audio output pipe.
	stdout io.ReadCloser
	// once ensures Close kills the process only once.
	once sync.Once
}

// Read copies encoded audio from FFmpeg's stdout.
func (r *audioReader) Read(p []byte) (int, error) {
	return r.stdout.Read(p)
}

// Close stops the encoder. It closes stdout, kills the process if it is
// still running, and waits for it to exit. Extra Close calls are ignored.
func (r *audioReader) Close() error {
	r.once.Do(func() {
		_ = r.stdout.Close()
		if r.cmd.Process != nil {
			_ = r.cmd.Process.Kill()
		}
		_ = r.cmd.Wait()
	})
	return nil
}

// OpenAudio transcodes the audible portion of source to the station format.
// Playback bounds are applied with FFmpeg's -ss and -to options.
func OpenAudio(source *Metadata, opts TranscodeOptions) (io.ReadCloser, error) {
	if source == nil {
		return nil, fmt.Errorf("ffmpeg: nil source")
	}

	// Prefer Path; Filename is the analyze-time fallback.
	path := source.Path
	if path == "" {
		path = source.Filename
	}
	if path == "" {
		return nil, fmt.Errorf("ffmpeg: empty input path")
	}

	kwargs, err := transcodeKwArgs(source, opts)
	if err != nil {
		return nil, err
	}

	stream := ffmpeggo.Input(path).
		Output("-", kwargs).
		GlobalArgs("-hide_banner", "-nostdin", "-bitexact")
	cmd := stream.Compile()
	logCompiledStream(cmd.Path, stream.GetArgs())

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("ffmpeg: stdout: %w", err)
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return nil, fmt.Errorf("ffmpeg: stderr: %w", err)
	}

	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("ffmpeg: start: %w", err)
	}
	// Drain stderr so FFmpeg cannot block on a full pipe.
	go io.Copy(io.Discard, stderr)

	return &audioReader{cmd: cmd, stdout: stdout}, nil
}

// transcodeKwArgs builds encoder kwargs for the audible window of source.
func transcodeKwArgs(source *Metadata, opts TranscodeOptions) (ffmpeggo.KwArgs, error) {
	codec, muxer, err := encoderForFormat(opts.Format)
	if err != nil {
		return nil, err
	}

	bitrate := opts.Bitrate.Bitrate2Int()
	if bitrate <= 0 {
		return nil, fmt.Errorf("ffmpeg: invalid bitrate %q", opts.Bitrate)
	}
	sampleRate, err := outputSampleRate(opts.Format, opts.SampleRate)
	if err != nil {
		return nil, err
	}

	start, end := source.PlaybackBounds()
	speed := source.PlaybackSpeed
	if speed <= 0 {
		speed = 1
	}
	// The playhead counts heard time. -ss and -to stay on the source timeline.
	if opts.StartOffset > 0 {
		start += time.Duration(float64(opts.StartOffset) * speed)
	}
	if end > 0 && start >= end {
		return nil, fmt.Errorf("ffmpeg: start offset %s is past audible end", opts.StartOffset)
	}
	// Strip global and audio-stream tags from the source container.
	// Listener-facing fields from Analyze are written back below.
	kwargs := ffmpeggo.KwArgs{
		"map":              "0:a:0",
		"map_metadata":     -1,
		"map_metadata:s:a": -1,
		"map_chapters":     -1,
		"flags":            "+bitexact",
		"fflags":           "+bitexact",
		"c:a":              codec,
		"b:a":              fmt.Sprintf("%dk", encoderBitrate(opts.Format, bitrate)),
		"ar":               sampleRate,
		"f":                muxer,
		"ss":               formatSeconds(start),
		"to":               formatSeconds(end),
	}
	if tempo := atempoFilter(speed); tempo != "" {
		kwargs["af"] = tempo
	}
	if meta := songMetadataArgs(source, opts.Format); len(meta) > 0 {
		kwargs["metadata"] = meta
	}
	if opts.Format == atypes.FormatMP3 {
		// Version 0 disables the muxer ID3 tag. A live body that starts
		// with TLEN makes HTML5 fire ended at the first song.
		kwargs["id3v2_version"] = 0
		kwargs["write_xing"] = 0
	}
	applyConstantBitrate(kwargs, opts.Format, bitrate)
	return kwargs, nil
}

// atempoFilter builds an FFmpeg atempo chain. One atempo accepts 0.5 to 2,
// so faster or slower rates are split into several filters. 1 returns empty.
func atempoFilter(speed float64) string {
	if speed <= 0 || speed == 1 {
		return ""
	}
	var parts []string
	remaining := speed
	for remaining > 2 {
		parts = append(parts, "atempo=2")
		remaining /= 2
	}
	for remaining < 0.5 {
		parts = append(parts, "atempo=0.5")
		remaining /= 0.5
	}
	parts = append(parts, "atempo="+strconv.FormatFloat(remaining, 'f', -1, 64))
	return strings.Join(parts, ",")
}

// encoderBitrate is the -b:a value passed to FFmpeg. MP3 and Opus honor
// the station kbps. Native AAC treats b:a as a quality hint and writes
// about 90% of that number, so we ask for more and land on station rate.
func encoderBitrate(format atypes.Format, stationKbps int) int {
	if format == atypes.FormatAAC {
		return (stationKbps*10 + 8) / 9
	}
	return stationKbps
}

// applyConstantBitrate forces CBR so listener bytes match the configured
// kbps on the wall clock. VBR and bit-reservoir modes would make each
// second of audio a different size and starve or overfill HTTP buffers.
func applyConstantBitrate(kwargs ffmpeggo.KwArgs, format atypes.Format, bitrate int) {
	rate := fmt.Sprintf("%dk", encoderBitrate(format, bitrate))
	switch format {
	case atypes.FormatMP3:
		// ABR and the bit reservoir let lame steal bits across frames.
		kwargs["abr"] = 0
		kwargs["reservoir"] = 0
	case atypes.FormatAAC:
		// twoloop plus locked min/max/buf; b:a is already the compensated
		// native-AAC target from encoderBitrate.
		kwargs["aac_coder"] = "twoloop"
		kwargs["minrate"] = rate
		kwargs["maxrate"] = rate
		kwargs["bufsize"] = rate
	case atypes.FormatOPUS:
		// libopus VBR overshoots b:a; CBR audio mode keeps the payload flat.
		kwargs["application"] = "audio"
		kwargs["vbr"] = "off"
	}
}

// songMetadataArgs returns FFmpeg -metadata entries for listener-facing tags.
// format is accepted so every muxer shares this helper; cover art is not
// written here because live Opus comment pages must stay small.
func songMetadataArgs(source *Metadata, format atypes.Format) []string {
	if source == nil {
		return nil
	}
	var meta []string
	appendMeta := func(key, value string) {
		if value != "" {
			meta = append(meta, key+"="+value)
		}
	}
	appendMeta("title", source.Title)
	appendMeta("artist", source.Artist)
	appendMeta("album", source.Album)
	appendMeta("genre", source.Genre)
	if source.Year > 0 {
		appendMeta("date", strconv.Itoa(source.Year))
	}
	if source.TrackNumber > 0 {
		appendMeta("track", strconv.Itoa(source.TrackNumber))
	}
	return meta
}

// encoderForFormat maps a station format to an FFmpeg codec and muxer name.
func encoderForFormat(format atypes.Format) (codec string, muxer string, err error) {
	switch format {
	case atypes.FormatAAC:
		return "aac", "adts", nil
	case atypes.FormatMP3:
		return "libmp3lame", "mp3", nil
	case atypes.FormatOPUS:
		// libopus in the "opus" muxer is Ogg (RFC 7845). Header pages are
		// written once at the start of stdout; pkg/stream replays them to
		// late HTTP listeners. FFmpeg does not do that replay itself.
		return "libopus", "opus", nil
	default:
		return "", "", fmt.Errorf("ffmpeg: unsupported format %q", format)
	}
}

// outputSampleRate returns the encoder sample rate. Opus only supports a
// fixed set of rates; other requested rates are coerced to 48 kHz.
func outputSampleRate(format atypes.Format, sampleRate atypes.SampleRate) (int, error) {
	hz := sampleRate.SampleRate2Int()
	if hz <= 0 {
		return 0, fmt.Errorf("ffmpeg: invalid sample rate %q", sampleRate)
	}
	if format == atypes.FormatOPUS {
		switch hz {
		case 8000, 12000, 16000, 24000, 48000:
			return hz, nil
		default:
			return 48000, nil
		}
	}
	return hz, nil
}

// formatSeconds formats a duration as a fixed-precision FFmpeg timestamp.
func formatSeconds(value time.Duration) string {
	return strconv.FormatFloat(value.Seconds(), 'f', 6, 64)
}
