package ffmpeg

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/jpeg"
	"net/http"
	"strings"

	"github.com/go-flac/flacpicture/v2"

	_ "image/png"
)

const (
	// maxVorbisPictureBytes is the largest METADATA_BLOCK_PICTURE we will
	// put in a live Opus stream. Larger source art is JPEG-compressed to
	// fit so the cover still travels in OpusTags, not on the websocket.
	maxVorbisPictureBytes = 48 * 1024
	maxCoverEdge          = 320
)

// vorbisPicture encodes album art as a base64 FLAC picture block for
// OpusTags METADATA_BLOCK_PICTURE. The picture structure comes from
// flacpicture; FFmpeg writes it into the Ogg comment header.
func vorbisPicture(art *Artwork) string {
	if art == nil || len(art.Data) == 0 {
		return ""
	}
	if encoded := encodeVorbisPicture(art.Data, art.MimeType); encoded != "" {
		return encoded
	}
	compressed := compressArtwork(art.Data)
	if len(compressed) == 0 {
		return ""
	}
	return encodeVorbisPicture(compressed, "image/jpeg")
}

func encodeVorbisPicture(data []byte, mime string) string {
	if len(data) == 0 {
		return ""
	}
	if mime == "" {
		mime = http.DetectContentType(data)
	}
	if i := strings.IndexByte(mime, ';'); i >= 0 {
		mime = mime[:i]
	}
	pic, err := flacpicture.NewFromImageData(
		flacpicture.PictureTypeFrontCover,
		"Front cover",
		data,
		mime,
	)
	if err != nil {
		return ""
	}
	encoded := base64.StdEncoding.EncodeToString(pic.Marshal().Data)
	if len(encoded) > maxVorbisPictureBytes {
		return ""
	}
	return encoded
}

func compressArtwork(data []byte) []byte {
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil
	}
	edges := []int{maxCoverEdge, 192, 128}
	qualities := []int{70, 50, 35, 20}
	for _, edge := range edges {
		resized := resizeImage(img, edge)
		for _, quality := range qualities {
			var buf bytes.Buffer
			if err := jpeg.Encode(&buf, resized, &jpeg.Options{Quality: quality}); err != nil {
				continue
			}
			if encodeVorbisPicture(buf.Bytes(), "image/jpeg") != "" {
				return buf.Bytes()
			}
		}
	}
	return nil
}

func resizeImage(src image.Image, maxEdge int) image.Image {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return src
	}
	if w <= maxEdge && h <= maxEdge {
		return src
	}
	scale := float64(maxEdge) / float64(w)
	if sh := float64(maxEdge) / float64(h); sh < scale {
		scale = sh
	}
	nw := int(float64(w) * scale)
	nh := int(float64(h) * scale)
	if nw < 1 {
		nw = 1
	}
	if nh < 1 {
		nh = 1
	}
	dst := image.NewRGBA(image.Rect(0, 0, nw, nh))
	for y := 0; y < nh; y++ {
		for x := 0; x < nw; x++ {
			dst.Set(x, y, src.At(b.Min.X+x*w/nw, b.Min.Y+y*h/nh))
		}
	}
	return dst
}
