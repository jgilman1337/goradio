package atypes

import (
	"fmt"
	"path/filepath"
	"strings"
)

// DefaultFormat is the station codec when the manifest omits
// audio_stream.format. The full default stream is MP3 at 192 kbps / 44100 Hz.
const DefaultFormat = FormatMP3

//go:generate go tool go-enum --marshal --forceupper --mustparse --values --names

// Format is a station output audio codec and muxer.
// ENUM(AAC, MP3, OPUS)
type Format string

// MimeType returns the content type used when serving this audio format.
func (f Format) MimeType() string {
	switch f {
	case FormatAAC:
		return "audio/aac"
	case FormatMP3:
		return "audio/mpeg"
	case FormatOPUS:
		return "audio/ogg"
	default:
		return "application/octet-stream"
	}
}

// FormatFromExtension attempts to convert an extension to a Format.
func FormatFromExtension(ext string) (Format, error) {
	switch strings.ToLower(strings.TrimPrefix(ext, ".")) {
	case "aac", "m4a":
		return FormatAAC, nil
	case "mp3":
		return FormatMP3, nil
	case "opus":
		return FormatOPUS, nil
	}
	return "", fmt.Errorf("atypes: invalid format: %s", ext)
}

// FormatFromFilename attempts to convert a filename to a Format.
func FormatFromFilename(filename string) (Format, error) {
	ext := strings.ToLower(filepath.Ext(filename))
	return FormatFromExtension(ext)
}

// FormatFromMimeType attempts to convert a MIME type to a Format.
func FormatFromMimeType(mimeType string) (Format, error) {
	switch strings.ToLower(mimeType) {
	case "audio/aac", "audio/m4a":
		return FormatAAC, nil
	case "audio/mp3", "audio/mpeg":
		return FormatMP3, nil
	case "audio/opus", "audio/ogg", "audio/ogg; codecs=opus":
		return FormatOPUS, nil
	}
	return "", fmt.Errorf("atypes: invalid mime type: %s", mimeType)
}
