package ffmpeg

import "time"

// Metadata represents the metadata for a media file.
type Metadata struct {
	// Title is the title of the media file.
	Title string
	// Artist is the artist of the media file.
	Artist string
	// Album is the album of the media file.
	Album string
	// TrackNumber is the track number of the media file.
	TrackNumber int
	// Genre is the genre of the media file.
	Genre string
	// Year is the year of the media file.
	Year int
	// Duration is the duration of the media file.
	Duration time.Duration

	// Artwork is the artwork of the media file.
	Artwork *Artwork
	// Silence is the surrounding silence intervals for the media file.
	Silence *Silence

	// Path is the path of the media file.
	Path string
	// Filename is the filename of the media file.
	Filename string
	// MimeType is the MIME type of the media file.
	MimeType string
}

// Artwork represents the artwork for a media file.
type Artwork struct {
	// Data is the raw data of the artwork.
	Data []byte
	// MimeType is the MIME type of the artwork.
	MimeType string
	// Width is the width of the artwork.
	Width int
	// Height is the height of the artwork.
	Height int
}

// Silence represents the surrounding silence intervals for a media file.
type Silence struct {
	// SilenceStart is the start time of the silence.
	SilenceStart time.Duration
	// SilenceEnd is the end time of the silence.
	SilenceEnd time.Duration
}
