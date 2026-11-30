package ffmpeg

import (
	"encoding/json"
	"os/exec"
	"strings"
	"sync"
	"time"
)

var (
	// versionOnce ensures FFmpeg version detection runs only once.
	versionOnce sync.Once
	// runtimeVersion stores the detected FFmpeg version.
	runtimeVersion string
)

// RuntimeVersion returns the installed FFmpeg version, or "unknown" when it
// cannot be determined.
func RuntimeVersion() string {
	versionOnce.Do(func() {
		output, err := exec.Command("ffmpeg", "-version").Output()
		if err != nil {
			runtimeVersion = "unknown"
			return
		}
		fields := strings.Fields(strings.SplitN(string(output), "\n", 2)[0])
		if len(fields) >= 3 {
			runtimeVersion = fields[2]
			return
		}
		runtimeVersion = "unknown"
	})
	return runtimeVersion
}

// Metadata represents the metadata for a media file.
type Metadata struct {
	// Title is the title of the media file.
	Title string `json:"title" yaml:"title" mapstructure:"title"`
	// Artist is the artist of the media file.
	Artist string `json:"artist" yaml:"artist" mapstructure:"artist"`
	// Album is the album of the media file.
	Album string `json:"album" yaml:"album" mapstructure:"album"`
	// TrackNumber is the track number of the media file.
	TrackNumber int `json:"track_number" yaml:"track_number" mapstructure:"track_number"`
	// Genre is the genre of the media file.
	Genre string `json:"genre" yaml:"genre" mapstructure:"genre"`
	// Year is the year of the media file.
	Year int `json:"year" yaml:"year" mapstructure:"year"`
	// Duration is the duration of the media file.
	Duration time.Duration `json:"-" yaml:"duration" mapstructure:"duration"`

	// Artwork is the artwork of the media file.
	Artwork *Artwork `json:"artwork" yaml:"artwork" mapstructure:"artwork"`
	// Silence is the surrounding silence intervals for the media file.
	Silence *Silence `json:"silence,omitempty" yaml:"silence" mapstructure:"silence"`

	// Path is the filesystem path of the source file.
	Path string `json:"path" yaml:"path" mapstructure:"path"`
	// Filename is the base name of Path, not a second copy of Path.
	Filename string `json:"filename" yaml:"filename" mapstructure:"filename"`
	// MimeType is the station stream MIME type this song is encoded as.
	MimeType string `json:"mime_type" yaml:"mime_type" mapstructure:"mime_type"`
	// PlaybackFailed is true when the encoder could not play this file.
	// Previous-queue entries use it so clients can show that the track did not air.
	PlaybackFailed bool `json:"failed,omitempty" yaml:"-" mapstructure:"-"`

	// Plugin is true when a source plugin produced this song. The queue prefers
	// it over library filler and deletes its file after playback.
	Plugin bool `json:"-" yaml:"-" mapstructure:"-"`

	// PlaybackSpeed is the FFmpeg atempo rate for this song.
	// 0 and 1 leave the audio unchanged. Listeners still play the stream at 1x.
	PlaybackSpeed float64 `json:"-" yaml:"-" mapstructure:"-"`
}

// Artwork represents the artwork for a media file.
type Artwork struct {
	// Data is the raw data of the artwork.
	Data []byte `json:"data" yaml:"data" mapstructure:"-"`
	// MimeType is the MIME type of the artwork.
	MimeType string `json:"mime_type" yaml:"mime_type" mapstructure:"-"`
	// Width is the width of the artwork.
	Width int `json:"width" yaml:"width" mapstructure:"width"`
	// Height is the height of the artwork.
	Height int `json:"height" yaml:"height" mapstructure:"height"`
}

// Silence represents the surrounding silence intervals for a media file.
type Silence struct {
	// SilenceStart is when leading silence ends and audible content begins.
	SilenceStart time.Duration `json:"-" yaml:"silence_start" mapstructure:"silence_start"`
	// SilenceEnd is when trailing silence begins and audible content ends.
	SilenceEnd time.Duration `json:"-" yaml:"silence_end" mapstructure:"silence_end"`
	// OriginalDuration is the duration of the media file before silence was removed.
	OriginalDuration time.Duration `json:"-" yaml:"original_duration" mapstructure:"original_duration"`
}

// MarshalJSON writes silence timestamps as milliseconds instead of the raw
// nanosecond representation used internally by time.Duration.
func (s Silence) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		SilenceStartMS     int64 `json:"silence_start_ms"`
		SilenceEndMS       int64 `json:"silence_end_ms"`
		OriginalDurationMS int64 `json:"original_duration_ms"`
	}{
		SilenceStartMS:     s.SilenceStart.Milliseconds(),
		SilenceEndMS:       s.SilenceEnd.Milliseconds(),
		OriginalDurationMS: s.OriginalDuration.Milliseconds(),
	})
}

// UnmarshalJSON reads millisecond silence timestamps into time.Duration
// values used by the analysis and playback code.
func (s *Silence) UnmarshalJSON(data []byte) error {
	var encoded struct {
		SilenceStartMS     int64 `json:"silence_start_ms"`
		SilenceEndMS       int64 `json:"silence_end_ms"`
		OriginalDurationMS int64 `json:"original_duration_ms"`
	}
	if err := json.Unmarshal(data, &encoded); err != nil {
		return err
	}
	s.SilenceStart = time.Duration(encoded.SilenceStartMS) * time.Millisecond
	s.SilenceEnd = time.Duration(encoded.SilenceEndMS) * time.Millisecond
	s.OriginalDuration = time.Duration(encoded.OriginalDurationMS) * time.Millisecond
	return nil
}

// MarshalJSON writes media duration as milliseconds while preserving the
// internal time.Duration representation for calculations.
func (m Metadata) MarshalJSON() ([]byte, error) {
	type metadataJSON Metadata
	duration := m.Duration
	if playable := m.PlayableDuration(); playable > 0 {
		duration = playable
	}
	if m.Silence != nil {
		if m.Silence.SilenceStart == 0 && m.Silence.SilenceEnd == 0 {
			m.Silence = nil
		} else if m.Silence.OriginalDuration <= 0 {
			silence := *m.Silence
			silence.OriginalDuration = m.Duration
			m.Silence = &silence
		}
	}

	return json.Marshal(struct {
		metadataJSON
		Duration int64 `json:"duration"`
	}{
		metadataJSON: metadataJSON(m),
		Duration:     duration.Milliseconds(),
	})
}

// UnmarshalJSON reads media duration in milliseconds into the time.Duration used
// by the analysis and playback code.
func (m *Metadata) UnmarshalJSON(data []byte) error {
	type metadataJSON Metadata
	var encoded struct {
		*metadataJSON
		Duration *int64 `json:"duration"`
	}
	encoded.metadataJSON = (*metadataJSON)(m)
	if err := json.Unmarshal(data, &encoded); err != nil {
		return err
	}
	if encoded.Duration != nil {
		m.Duration = time.Duration(*encoded.Duration) * time.Millisecond
	}
	if m.Silence != nil && m.Silence.OriginalDuration > 0 {
		m.Duration = m.Silence.OriginalDuration
	}
	return nil
}

// PlaybackBounds returns the audible start and end of the media file.
// Leading silence is skipped at the start; trailing silence is cut at the end.
func (m *Metadata) PlaybackBounds() (start, end time.Duration) {
	if m == nil {
		return 0, 0
	}
	return playbackBounds(m.Duration, m.Silence)
}

// PlayableDuration is the audible length after boundary silence is removed.
func (m *Metadata) PlayableDuration() time.Duration {
	start, end := m.PlaybackBounds()
	if end <= start {
		return 0
	}
	span := end - start
	speed := m.PlaybackSpeed
	// Unset and 1x report the source window. A faster rate shortens what listeners hear.
	if speed <= 0 || speed == 1 {
		return span
	}
	return time.Duration(float64(span) / speed)
}

// playbackBounds maps container duration and silencedetect results onto the
// audible window used for -ss/-to. Invalid windows fall back to the full file
// so a bad silence parse cannot produce a zero-length encode.
func playbackBounds(duration time.Duration, silence *Silence) (start, end time.Duration) {
	start = 0
	end = duration
	if silence == nil {
		return start, end
	}
	if silence.SilenceStart > 0 && silence.SilenceStart < end {
		start = silence.SilenceStart
	}
	if silence.SilenceEnd > 0 && silence.SilenceEnd < end {
		end = silence.SilenceEnd
	}
	if end <= start {
		return 0, duration
	}
	return start, end
}
