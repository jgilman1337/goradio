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

const (
	// defaultWordmarkFont is the ImageMagick font family used when
	// GORADIO_WORDMARK_FONT is unset.
	defaultWordmarkFont = "sans-serif"
	// wordmarkFontEnv overrides the ImageMagick font name for wordmarks.
	wordmarkFontEnv = "GORADIO_WORDMARK_FONT"
)

// GenerateWordmarkOptions are the options for generating a wordmark.
type GenerateWordmarkOptions struct {
	// SquareSize is the output width and height in pixels.
	SquareSize int
	// FontSizeRatio is the label point size as a fraction of SquareSize.
	FontSizeRatio float64
	// Format is the output image format.
	Format Format
	// Color is the background fill; the text is drawn in white.
	Color color.Color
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
	if options == nil {
		options = DefaultGenerateWordmarkOptions()
	}
	if options.SquareSize <= 0 {
		return nil, fmt.Errorf("imagemagick: square size must be positive")
	}
	if options.FontSizeRatio <= 0 {
		return nil, fmt.Errorf("imagemagick: font size ratio must be positive")
	}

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

	args := []string{
		"-size", size + "x" + size,
		"-background", colorValue,
		"-fill", "#ffffff",
		"-gravity", "center",
		"-font", wordmarkFont(),
		"-pointsize", fontSize,
		"label:" + text,
		"-trim", "+repage",
		"-resize", size + "x" + size + ">",
		"-gravity", "center",
		"-extent", size + "x" + size,
		output,
	}

	if output, err := exec.Command(magickPath, args...).CombinedOutput(); err != nil {
		return nil, fmt.Errorf("imagemagick: %w: %s", err, output)
	}

	return os.ReadFile(output)
}

// wordmarkFont is the ImageMagick -font value. Alpine images set
// GORADIO_WORDMARK_FONT because magick does not resolve the CSS family
// sans-serif to DejaVu there.
func wordmarkFont() string {
	font := strings.TrimSpace(os.Getenv(wordmarkFontEnv))
	// Keep the desktop default when the override is omitted.
	if font == "" {
		return defaultWordmarkFont
	}
	return font
}
