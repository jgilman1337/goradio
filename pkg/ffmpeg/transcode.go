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
	Format     atypes.Format
	Bitrate    atypes.Bitrate
	SampleRate atypes.SampleRate
}

// OpenAudio transcodes the audible portion of source to the station format.
// Playback bounds are applied with FFmpeg's -ss and -to options.
func OpenAudio(source *Metadata, opts TranscodeOptions) (io.ReadCloser, error) {
	if source == nil {
		return nil, fmt.Errorf("ffmpeg: nil source")
	}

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
		GlobalArgs("-hide_banner", "-nostdin")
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
	go io.Copy(io.Discard, stderr)

	return &audioReader{cmd: cmd, stdout: stdout}, nil
}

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
	// -map_metadata -1 drops container tags from the source (encoder,
	// copyright, iTunes sort names, etc.). Title/artist/album/cover are
	// written back from Analyze, not copied through.
	kwargs := ffmpeggo.KwArgs{
		"map":          "0:a:0",
		"map_metadata": -1,
		"c:a":          codec,
		"b:a":          fmt.Sprintf("%dk", bitrate),
		"ar":           sampleRate,
		"f":            muxer,
		"ss":           formatSeconds(start),
		"to":           formatSeconds(end),
	}
	if meta := songMetadataArgs(source, opts.Format); len(meta) > 0 {
		kwargs["metadata"] = meta
	}
	if opts.Format == atypes.FormatMP3 {
		kwargs["id3v2_version"] = 4
	}
	return kwargs, nil
}

func songMetadataArgs(source *Metadata, format atypes.Format) []string {
	if source == nil {
		return nil
	}
	var meta []string
	if source.Title != "" {
		meta = append(meta, "title="+source.Title)
	}
	if source.Artist != "" {
		meta = append(meta, "artist="+source.Artist)
	}
	if source.Album != "" {
		meta = append(meta, "album="+source.Album)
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

func formatSeconds(value time.Duration) string {
	return strconv.FormatFloat(value.Seconds(), 'f', 6, 64)
}

type audioReader struct {
	cmd    *exec.Cmd
	stdout io.ReadCloser
	once   sync.Once
}

func (r *audioReader) Read(p []byte) (int, error) {
	return r.stdout.Read(p)
}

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
