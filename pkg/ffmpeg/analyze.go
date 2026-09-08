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
	silenceStartRE = regexp.MustCompile(`silence_start:\s*([0-9.]+)`)
	silenceEndRE   = regexp.MustCompile(`silence_end:\s*([0-9.]+)`)
)

// Analyze returns metadata, artwork, and boundary silence for a media file.
func Analyze(path string, silenceParams *SilenceParams) (*Metadata, error) {
	// Use default silence parameters if not provided.
	if silenceParams == nil {
		silenceParams = DefaultSilenceParams()
	}

	// Get metadata from the media file.
	metadata, err := getMetadata(path)
	if err != nil {
		return nil, err
	}

	// Detect silence from the media file.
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
	// Build the silencedetect filter arguments and run the command.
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
		SilenceStart: leadingEnd,
		SilenceEnd:   trailingStart,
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

	// Run the command to extract the artwork.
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

	// Check if the artwork is empty.
	if output.Len() == 0 {
		return nil, errors.New("ffmpeg: attached artwork is empty")
	}

	return output.Bytes(), nil
}

// getMetadata uses go-ffprobe to read typed format and stream metadata.
func getMetadata(path string) (*Metadata, error) {
	// Check if the input path is empty or does not exist.
	if path == "" {
		return nil, errors.New("ffmpeg: empty input path")
	}
	if _, err := os.Stat(path); err != nil {
		return nil, fmt.Errorf("ffmpeg: input: %w", err)
	}

	// Probe the media file and extract the metadata.
	data, err := ffprobe.ProbeURL(context.Background(), path)
	if err != nil {
		return nil, fmt.Errorf("ffprobe: %w", err)
	}
	if data.Format == nil {
		return nil, errors.New("ffmpeg: missing format metadata")
	}

	// Set the metadata.
	metadata := &Metadata{
		Duration: data.Format.Duration(),
		Filename: path,
		MimeType: mime.TypeByExtension(filepath.Ext(path)),
	}
	metadata.Title, _ = data.Format.TagList.GetString("title")
	metadata.Artist, _ = data.Format.TagList.GetString("artist")
	metadata.Album, _ = data.Format.TagList.GetString("album")
	metadata.Genre, _ = data.Format.TagList.GetString("genre")
	metadata.TrackNumber = tagInt(data.Format.TagList, "track")
	metadata.Year = tagInt(data.Format.TagList, "date")

	// Extract the artwork from the media file if it exists.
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

func firstArtworkStream(data *ffprobe.ProbeData) *ffprobe.Stream {
	// Embedded album art is represented as a video stream with attached_pic.
	for _, stream := range data.Streams {
		if stream != nil && stream.CodecType == "video" && stream.Disposition.AttachedPic == 1 {
			return stream
		}
	}
	return nil
}

// tagInt extracts the integer value of a tag from the tags.
func tagInt(tags ffprobe.Tags, name string) int {
	value, err := tags.GetInt(name)
	if err != nil {
		valueString, stringErr := tags.GetString(name)
		if stringErr != nil {
			return 0
		}
		value, _ = strconv.ParseInt(strings.Split(valueString, "/")[0], 10, 64)
	}

	return int(value)
}
