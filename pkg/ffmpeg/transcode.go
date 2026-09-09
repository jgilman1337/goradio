package ffmpeg

import (
	"fmt"
	"io"
	"os/exec"
	"strconv"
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
		"b:a":              fmt.Sprintf("%dk", bitrate),
		"ar":               sampleRate,
		"f":                muxer,
		"ss":               formatSeconds(start),
		"to":               formatSeconds(end),
	}
	if meta := songMetadataArgs(source, opts.Format); len(meta) > 0 {
		kwargs["metadata"] = meta
	}
	if opts.Format == atypes.FormatMP3 {
		kwargs["id3v2_version"] = 4
	}
	return kwargs, nil
}

// songMetadataArgs returns FFmpeg -metadata entries for listener-facing tags.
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
	appendMeta("album_artist", source.AlbumArtist)
	appendMeta("composer", source.Composer)
	appendMeta("genre", source.Genre)
	appendMeta("copyright", source.Copyright)
	appendMeta("date", source.Date)
	appendMeta("track", source.Track)
	appendMeta("disc", source.Disc)
	if source.Date == "" && source.Year > 0 {
		appendMeta("date", strconv.Itoa(source.Year))
	}
	if source.Track == "" && source.TrackNumber > 0 {
		appendMeta("track", strconv.Itoa(source.TrackNumber))
	}
	if source.Disc == "" && source.DiscNumber > 0 {
		appendMeta("disc", strconv.Itoa(source.DiscNumber))
	}
	if length := source.PlayableDuration(); length > 0 {
		// duration / duration_ms are audible length after boundary silence.
		appendMeta("duration", formatSeconds(length))
		appendMeta("duration_ms", strconv.FormatInt(length.Milliseconds(), 10))
	}
	// Opus cover art lives in Vorbis comments. Mapping a JPEG as a video
	// stream would put Theora in the radio body; METADATA_BLOCK_PICTURE
	// stays in OpusTags. MP3/AAC covers go out as ID3 APIC instead.
	if format == atypes.FormatOPUS {
		if pic := vorbisPicture(source.Artwork); pic != "" {
			meta = append(meta, "METADATA_BLOCK_PICTURE="+pic)
		}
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
