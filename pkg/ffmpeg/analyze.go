package ffmpeg

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	ffmpeggo "github.com/warmans/ffmpeg-go/v2"
	ffprobe "gopkg.in/vansante/go-ffprobe.v2"
)

var (
	// silenceStartRE captures silencedetect timestamps where quiet audio begins.
	silenceStartRE = regexp.MustCompile(`silence_start:\s*([0-9.]+)`)
	// silenceEndRE captures silencedetect timestamps where quiet audio ends.
	silenceEndRE = regexp.MustCompile(`silence_end:\s*([0-9.]+)`)
)

// Analyze returns metadata, artwork, and boundary silence for a media file.
func Analyze(path string, silenceParams *SilenceParams) (*Metadata, error) {
	// Callers may omit params; use the package defaults so detection is consistent.
	if silenceParams == nil {
		silenceParams = DefaultSilenceParams()
	}

	metadata, err := getMetadata(path)
	if err != nil {
		return nil, err
	}

	// Attach leading/trailing silence after tags so PlaybackBounds can skip it.
	metadata.Silence, err = detectSilence(path, metadata.Duration, silenceParams)
	if err != nil {
		return nil, err
	}

	return metadata, nil
}

// absDuration returns the absolute value of the duration.
func absDuration(value time.Duration) time.Duration {
	if value < 0 {
		return -value
	}
	return value
}

// detectSilence runs FFmpeg's silencedetect filter and returns boundary silence.
func detectSilence(path string, duration time.Duration, silenceParams *SilenceParams) (*Silence, error) {
	// Decode audio only to a null muxer; diagnostics carry silencedetect lines.
	var diagnostics bytes.Buffer
	stream := ffmpeggo.Input(path).
		Output("-", ffmpeggo.KwArgs{
			"af":  fmt.Sprintf("silencedetect=n=%s:d=%g", silenceParams.Threshold, silenceParams.MinimumSilence.Seconds()),
			"f":   "null",
			"map": "0:a:0",
		}).
		GlobalArgs("-hide_banner", "-nostdin").
		WithErrorOutput(&diagnostics)
	err := runStream(stream)
	if err != nil {
		return nil, fmt.Errorf("ffmpeg silence detection: %w: %s", err, strings.TrimSpace(diagnostics.String()))
	}

	return parseBoundarySilence(diagnostics.String(), duration, silenceParams), nil
}

// parseBoundarySilence extracts leading and trailing silence from silencedetect output.
func parseBoundarySilence(output string, duration time.Duration, silenceParams *SilenceParams) *Silence {
	if silenceParams == nil {
		silenceParams = DefaultSilenceParams()
	}

	var leadingEnd, trailingStart time.Duration
	hasLeading := false
	var lastStart float64
	hasStart := false

	for _, line := range strings.Split(output, "\n") {
		if match := silenceStartRE.FindStringSubmatch(line); match != nil {
			start, _ := strconv.ParseFloat(match[1], 64)
			lastStart = start
			hasStart = true
			// Leading silence must begin at the file start, within tolerance.
			if !hasLeading && start <= silenceParams.SilenceTolerance.Seconds() {
				hasLeading = true
			}
			continue
		}

		if match := silenceEndRE.FindStringSubmatch(line); match != nil {
			end, _ := strconv.ParseFloat(match[1], 64)
			endDuration := durationFromSeconds(end)
			if hasLeading && leadingEnd == 0 {
				leadingEnd = endDuration
			}
			// Trailing silence is the interval that runs through EOF.
			if hasStart && duration > 0 && absDuration(endDuration-duration) <= silenceParams.SilenceTolerance {
				trailingStart = durationFromSeconds(lastStart)
			}
			hasStart = false
		}
	}

	// FFmpeg may omit silence_end when the file finishes while still silent.
	if hasStart {
		trailingStart = durationFromSeconds(lastStart)
	}

	return &Silence{
		SilenceStart:     leadingEnd,
		SilenceEnd:       trailingStart,
		OriginalDuration: duration,
	}
}

// durationFromSeconds converts a floating-point second value to a duration.
func durationFromSeconds(seconds float64) time.Duration {
	return time.Duration(seconds * float64(time.Second))
}

// extractArtwork extracts the artwork from the media file.
func extractArtwork(path string, streamIndex int) ([]byte, error) {
	// Pipe the attached picture to memory instead of creating an output file.
	var output bytes.Buffer
	var diagnostics bytes.Buffer

	stream := ffmpeggo.Input(path).
		Output("-", ffmpeggo.KwArgs{
			"c:v":      "copy",
			"f":        "image2pipe",
			"frames:v": "1",
			"map":      fmt.Sprintf("0:%d", streamIndex),
		}).
		GlobalArgs("-hide_banner", "-nostdin").
		WithOutput(&output).
		WithErrorOutput(&diagnostics)
	err := runStream(stream)
	if err != nil {
		return nil, fmt.Errorf("ffmpeg artwork extraction: %w: %s", err, strings.TrimSpace(diagnostics.String()))
	}

	if output.Len() == 0 {
		return nil, errors.New("ffmpeg: attached artwork is empty")
	}

	return output.Bytes(), nil
}

// getMetadata uses go-ffprobe to read typed format and stream metadata.
func getMetadata(path string) (*Metadata, error) {
	if path == "" {
		return nil, errors.New("ffmpeg: empty input path")
	}
	if _, err := os.Stat(path); err != nil {
		return nil, fmt.Errorf("ffmpeg: input: %w", err)
	}

	data, err := ffprobe.ProbeURL(context.Background(), path)
	if err != nil {
		return nil, fmt.Errorf("ffprobe: %w", err)
	}
	if data.Format == nil {
		return nil, errors.New("ffmpeg: missing format metadata")
	}

	metadata := &Metadata{
		Duration: data.Format.Duration(),
		Filename: filepath.Base(path),
		MimeType: mime.TypeByExtension(filepath.Ext(path)),
	}
	// Format tags win; audio-stream tags fill fields the container left empty.
	applyListenerTags(metadata, data.Format.TagList)
	applyListenerTags(metadata, firstAudioTags(data))

	if artwork := firstArtworkStream(data); artwork != nil {
		artworkData, err := extractArtwork(path, artwork.Index)
		if err != nil {
			return nil, err
		}
		metadata.Artwork = &Artwork{
			Data:     artworkData,
			MimeType: http.DetectContentType(artworkData),
			Width:    artwork.Width,
			Height:   artwork.Height,
		}
	}

	return metadata, nil
}

// firstAudioTags returns tags from the first audio stream, if any.
func firstAudioTags(data *ffprobe.ProbeData) ffprobe.Tags {
	if data == nil {
		return nil
	}
	for _, stream := range data.Streams {
		if stream != nil && stream.CodecType == "audio" {
			return stream.TagList
		}
	}
	return nil
}

// applyListenerTags copies whitelist tags from ffprobe onto metadata.
// Format tags are applied first; audio-stream tags fill empty fields.
// Container junk (encoder, brands, sort names) is not copied.
// Vorbis TRACKNUMBER/DATE and WAV INFO fourccs map onto the same fields.
func applyListenerTags(metadata *Metadata, tags ffprobe.Tags) {
	if metadata == nil || len(tags) == 0 {
		return
	}
	// Keep an existing value so a later tag map cannot overwrite format tags.
	setString := func(dst *string, names ...string) {
		if *dst != "" {
			return
		}
		if value := tagString(tags, names...); value != "" {
			*dst = value
		}
	}
	setInt := func(dst *int, names ...string) {
		if *dst != 0 {
			return
		}
		if value := tagInt(tags, names...); value != 0 {
			*dst = value
		}
	}

	// ID3/MP4 use title/artist; Vorbis/FLAC/Opus use the same keys or
	// TRACKNUMBER; WAV INFO uses INAM/IART/IPRD/IGNR/ICRD/ITRK.
	setString(&metadata.Title, "title", "inam")
	setString(&metadata.Artist, "artist", "author", "iart")
	setString(&metadata.Album, "album", "iprd")
	setString(&metadata.Genre, "genre", "ignr")
	setInt(&metadata.TrackNumber, "track", "tracknumber", "track_number", "itrk")
	setInt(&metadata.Year, "year")
	if metadata.Year == 0 {
		metadata.Year = yearFromDate(tagString(tags, "date", "icrd"))
	}
}

// firstArtworkStream returns the attached-picture video stream, if present.
func firstArtworkStream(data *ffprobe.ProbeData) *ffprobe.Stream {
	// Embedded album art is represented as a video stream with attached_pic.
	for _, stream := range data.Streams {
		if stream != nil && stream.CodecType == "video" && stream.Disposition.AttachedPic == 1 {
			return stream
		}
	}
	return nil
}

// tagString returns the first non-empty tag among names, ignoring case.
func tagString(tags ffprobe.Tags, names ...string) string {
	if len(tags) == 0 {
		return ""
	}
	for _, name := range names {
		value, err := tags.GetString(name)
		if err == nil && strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	// GetString is case-sensitive; scan keys so TITLE still matches title.
	want := make(map[string]struct{}, len(names))
	for _, name := range names {
		want[strings.ToLower(name)] = struct{}{}
	}
	for key, raw := range tags {
		if _, ok := want[strings.ToLower(key)]; !ok {
			continue
		}
		value := strings.TrimSpace(fmt.Sprint(raw))
		if value != "" && value != "<nil>" {
			return value
		}
	}
	return ""
}

// tagInt extracts the integer value of a tag from the tags.
func tagInt(tags ffprobe.Tags, names ...string) int {
	if value := tagString(tags, names...); value != "" {
		parsed, _ := strconv.ParseInt(strings.Split(value, "/")[0], 10, 64)
		if parsed != 0 {
			return int(parsed)
		}
	}
	return 0
}

// yearFromDate returns the first four-digit year found in date, or 0.
func yearFromDate(date string) int {
	digits := 0
	year := 0
	for i := 0; i < len(date); i++ {
		c := date[i]
		if c >= '0' && c <= '9' {
			year = year*10 + int(c-'0')
			digits++
			if digits == 4 {
				return year
			}
			continue
		}
		digits = 0
		year = 0
	}
	return 0
}
