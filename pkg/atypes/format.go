package atypes

import (
	"fmt"
	"path/filepath"
	"strings"
)

//go:generate go tool go-enum --marshal --forceupper --mustparse --values --names

// ENUM(AAC, MP3, OGG, OPUS)
type Format string

// DefaultFormat is the default format for a station.
const DefaultFormat = FormatMP3

// MimeType returns the content type used when serving this audio format.
func (f Format) MimeType() string {
	switch f {
	case FormatAAC:
		return "audio/aac"
	case FormatMP3:
		return "audio/mpeg"
	case FormatOGG:
		return "audio/ogg"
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
	case "ogg":
		return FormatOGG, nil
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

// IsValidExtension checks if an extension is a valid Format.
func IsValidExtension(ext string) bool {
	_, err := FormatFromExtension(ext)
	return err == nil
}

// FormatFromMimeType attempts to convert a MIME type to a Format.
func FormatFromMimeType(mimeType string) (Format, error) {
	switch strings.ToLower(mimeType) {
	case "audio/aac", "audio/m4a":
		return FormatAAC, nil
	case "audio/mp3", "audio/mpeg":
		return FormatMP3, nil
	case "audio/ogg", "audio/oga":
		return FormatOGG, nil
	case "audio/opus", "audio/opus+ogg", "audio/x-opus+ogg":
		return FormatOPUS, nil
	}
	return "", fmt.Errorf("atypes: invalid mime type: %s", mimeType)
}
