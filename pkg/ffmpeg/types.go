package ffmpeg

import (
	"time"
)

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
	Duration time.Duration `json:"duration" yaml:"duration" mapstructure:"duration"`

	// Artwork is the artwork of the media file.
	Artwork *Artwork `json:"artwork" yaml:"artwork" mapstructure:"artwork"`
	// Silence is the surrounding silence intervals for the media file.
	Silence *Silence `json:"silence" yaml:"silence" mapstructure:"silence"`

	// Path is the path of the media file.
	Path string `json:"path" yaml:"path" mapstructure:"path"`
	// Filename is the filename of the media file.
	Filename string `json:"filename" yaml:"filename" mapstructure:"filename"`
	// MimeType is the MIME type of the media file.
	MimeType string `json:"mime_type" yaml:"mime_type" mapstructure:"mime_type"`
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
	return end - start
}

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

// Silence represents the surrounding silence intervals for a media file.
type Silence struct {
	// SilenceStart is when leading silence ends and audible content begins.
	SilenceStart time.Duration `json:"silence_start" yaml:"silence_start" mapstructure:"silence_start"`
	// SilenceEnd is when trailing silence begins and audible content ends.
	SilenceEnd time.Duration `json:"silence_end" yaml:"silence_end" mapstructure:"silence_end"`
}
