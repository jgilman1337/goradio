package atypes

import (
	"fmt"
	"path/filepath"
	"strings"
)

// DefaultFormat is the default format for a station.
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

// IsValidExtension reports whether a file extension is a playable source.
// Source containers such as Ogg are accepted even though Ogg is not a
// station output format.
func IsValidExtension(ext string) bool {
	switch strings.ToLower(strings.TrimPrefix(ext, ".")) {
	case "aac", "m4a", "mp3", "ogg", "oga", "opus":
		return true
	}
	return false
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
