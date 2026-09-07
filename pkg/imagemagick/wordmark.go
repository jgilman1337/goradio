package imagemagick

import (
	"fmt"
	"image/color"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// GenerateWordmarkOptions are the options for generating a wordmark.
type GenerateWordmarkOptions struct {
	SquareSize    int
	FontSizeRatio float64
	Format        Format
	Color         color.Color
}

// DefaultGenerateWordmarkOptions are the default options for generating a wordmark.
func DefaultGenerateWordmarkOptions() *GenerateWordmarkOptions {
	return &GenerateWordmarkOptions{
		SquareSize:    512,
		FontSizeRatio: 0.67,
		Format:        FormatJPG,
		Color:         RandomVibrantColor(),
	}
}

// GenerateWordmark generates a wordmark image from the given text using ImageMagick.
func GenerateWordmark(text string, options *GenerateWordmarkOptions) ([]byte, error) {
	// Apply defaults.
	if options == nil {
		options = DefaultGenerateWordmarkOptions()
	}
	if options.SquareSize <= 0 {
		return nil, fmt.Errorf("imagemagick: square size must be positive")
	}
	if options.FontSizeRatio <= 0 {
		return nil, fmt.Errorf("imagemagick: font size ratio must be positive")
	}

	// Validate format.
	format, err := FormatFromExtension(options.Format.String())
	if err != nil {
		return nil, err
	}
	formatExtension := strings.ToLower(format.String())

	// ImageMagick's color arguments use #RRGGBB[AA]. color.Color returns
	// 16-bit channels, so reduce them to the 8-bit values expected here.
	r, g, b, a := options.Color.RGBA()
	colorValue := fmt.Sprintf("#%02x%02x%02x%02x", r>>8, g>>8, b>>8, a>>8)
	size := strconv.Itoa(options.SquareSize)
	fontSize := strconv.Itoa(int(float64(options.SquareSize) * options.FontSizeRatio))

	// Create a temporary file to store the wordmark. Arguments are passed
	// directly to ImageMagick; no shell expansion or quoting is involved.
	tempDir, err := os.MkdirTemp("", "wordmark-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tempDir)
	output := filepath.Join(tempDir, "wordmark."+formatExtension)

	// Build the command arguments.
	args := []string{
		"-size", size + "x" + size,
		"-background", colorValue,
		"-fill", "#ffffff",
		"-gravity", "center",
		"-font", "sans-serif",
		"-pointsize", fontSize,
		"label:" + text,
		"-trim", "+repage",
		"-resize", size + "x" + size + ">",
		"-gravity", "center",
		"-extent", size + "x" + size,
		output,
	}

	// Execute the command.
	if output, err := exec.Command(magickPath, args...).CombinedOutput(); err != nil {
		return nil, fmt.Errorf("imagemagick: %w: %s", err, output)
	}

	// Read the output file into a byte slice.
	return os.ReadFile(output)
}
