package imagemagick

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
)

// Convert converts an image at inputPath to the requested format and size.
func Convert(inputPath string, format Format, width int, height int) ([]byte, error) {
	input, err := os.Open(inputPath)
	if err != nil {
		return nil, fmt.Errorf("imagemagick: open input %q: %w", inputPath, err)
	}
	defer input.Close()

	return convertReader(input, format, width, height)
}

// ConvertBytes converts an image from one format to another using ImageMagick.
func ConvertBytes(input []byte, format Format, width int, height int) ([]byte, error) {
	return convertReader(bytes.NewReader(input), format, width, height)
}

// convertReader converts an image from one format to another using ImageMagick.
func convertReader(input io.Reader, format Format, width int, height int) ([]byte, error) {
	// Validate the arguments.
	targetFormat, err := FormatFromExtension(format.String())
	if err != nil {
		return nil, err
	}
	if width <= 0 {
		return nil, fmt.Errorf("imagemagick: width must be positive")
	}
	if height <= 0 {
		return nil, fmt.Errorf("imagemagick: height must be positive")
	}

	// Build the command.
	// Using "-" for input and "<format>:-" for output keeps the conversion
	// entirely in memory and works with both magick and legacy convert.
	// The exclamation mark forces ImageMagick to scale in both dimensions,
	// including upscaling, so every result has the exact requested size.
	size := fmt.Sprintf("%dx%d!", width, height)
	args := []string{
		"-",
		"-resize", size,
		fmt.Sprintf("%s:-", targetFormat.String()),
	}
	command := exec.Command(magickPath, args...)
	command.Stdin = input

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
