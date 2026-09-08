package imagemagick

import (
	"fmt"
	"path/filepath"
	"strings"
)

// DefaultFormat is the default format for an image.
const DefaultFormat = FormatJPG

//go:generate go tool go-enum --marshal --forceupper --mustparse --values --names

// Format is an ImageMagick output image format.
// ENUM(JPG, PNG, WEBP)
type Format string

// MimeType returns the MIME type for the image format.
func (f Format) MimeType() string {
	switch f {
	case FormatJPG:
		return "image/jpeg"
	case FormatPNG:
		return "image/png"
	case FormatWEBP:
		return "image/webp"
	default:
		return "application/octet-stream"
	}
}

// FormatFromExtension attempts to convert an extension to a Format.
func FormatFromExtension(ext string) (Format, error) {
	switch strings.ToLower(strings.TrimPrefix(ext, ".")) {
	case "jpg", "jpeg":
		return FormatJPG, nil
	case "png":
		return FormatPNG, nil
	case "webp":
		return FormatWEBP, nil
	}
	return "", fmt.Errorf("imagemagick: invalid format: %s", ext)
}

// FormatFromFilename attempts to convert a filename to a Format.
func FormatFromFilename(filename string) (Format, error) {
	ext := strings.ToLower(filepath.Ext(filename))
	return FormatFromExtension(ext)
}

// FormatFromMimeType attempts to convert a MIME type to a Format.
func FormatFromMimeType(mimeType string) (Format, error) {
	switch strings.ToLower(mimeType) {
	case "image/jpeg":
		return FormatJPG, nil
	case "image/png":
		return FormatPNG, nil
	case "image/webp":
		return FormatWEBP, nil
	}
	return "", fmt.Errorf("imagemagick: invalid mime type: %s", mimeType)
}

// IsValidExtension checks if an extension is a valid Format.
func IsValidExtension(ext string) bool {
	_, err := FormatFromExtension(ext)
	return err == nil
}
