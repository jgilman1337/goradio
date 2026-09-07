package imagemagick

import (
	"bytes"
	"fmt"
	"os/exec"
)

// Convert converts an image from one format to another using ImageMagick.
func Convert(input []byte, format string) ([]byte, error) {
	// Validate format.
	targetFormat, err := FormatFromExtension(format)
	if err != nil {
		return nil, err
	}

	// Build the command.
	// Using "-" for input and "<format>:-" for output keeps the conversion
	// entirely in memory and works with both magick and legacy convert.
	args := []string{"-", fmt.Sprintf("%s:-", targetFormat.String())}
	command := exec.Command(magickPath, args...)
	command.Stdin = bytes.NewReader(input)

	// Capture stderr.
	var stderr bytes.Buffer
	command.Stderr = &stderr

	// Execute the command.
	output, err := command.Output()
	if err != nil {
		if message := stderr.String(); message != "" {
			return nil, fmt.Errorf("imagemagick: %w: %s", err, message)
		}
		return nil, fmt.Errorf("imagemagick: %w", err)
	}

	return output, nil
}
