package ffmpeg

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"testing"

	"github.com/go-flac/flacpicture/v2"
)

// TestVorbisPictureEncodesJPEG checks that a small JPEG becomes a non-empty
// METADATA_BLOCK_PICTURE comment value.
func TestVorbisPictureEncodesJPEG(t *testing.T) {
	pic := tinyJPEG(t)
	block, err := flacpicture.NewFromImageData(
		flacpicture.PictureTypeFrontCover,
		"Front cover",
		pic,
		"image/jpeg",
	)
	if err != nil {
		t.Fatalf("NewFromImageData: %v", err)
	}
	if len(block.ImageData) == 0 {
		t.Fatal("empty image data")
	}
	if got := vorbisPicture(&Artwork{Data: pic, MimeType: "image/jpeg"}); got == "" {
		t.Fatal("vorbisPicture returned empty")
	}
}

// TestVorbisPictureFitsCap checks that oversized cover art is compressed
// until the encoded Vorbis picture stays under the live-stream size cap.
func TestVorbisPictureFitsCap(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 1024, 1024))
	for y := 0; y < 1024; y++ {
		for x := 0; x < 1024; x++ {
			img.Set(x, y, color.RGBA{R: uint8(x), G: uint8(y), B: uint8(x + y), A: 255})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 100}); err != nil {
		t.Fatalf("jpeg: %v", err)
	}
	got := vorbisPicture(&Artwork{Data: buf.Bytes(), MimeType: "image/jpeg"})
	if got == "" {
		t.Fatal("cover must be written into OpusTags")
	}
	if len(got) > maxVorbisPictureBytes {
		t.Fatalf("picture is %d bytes, cap is %d", len(got), maxVorbisPictureBytes)
	}
}
