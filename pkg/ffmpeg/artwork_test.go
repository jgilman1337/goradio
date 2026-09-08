package ffmpeg

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"testing"

	"github.com/go-flac/flacpicture/v2"
)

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

func TestVorbisPictureOmitsLargeImages(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 512, 512))
	for y := 0; y < 512; y++ {
		for x := 0; x < 512; x++ {
			img.Set(x, y, color.RGBA{R: uint8(x), G: uint8(y), A: 255})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatalf("jpeg: %v", err)
	}
	if len(buf.Bytes()) <= maxVorbisPictureBytes/2 {
		t.Fatalf("test jpeg too small (%d) to exercise the cap", buf.Len())
	}
	if got := vorbisPicture(&Artwork{Data: buf.Bytes(), MimeType: "image/jpeg"}); got != "" {
		t.Fatal("large covers must not be written into live OpusTags")
	}
}
