package ffmpeg

import (
	"encoding/base64"
	"net/http"
	"strings"

	"github.com/go-flac/flacpicture/v2"
)

const (
	// maxVorbisPictureBytes is the largest METADATA_BLOCK_PICTURE we will
	// put in a live Opus stream. A 512×512 JPEG from a YouTube attached PNG
	// becomes a ~60KiB Ogg comment page; native HTML5 Opus players then
	// parse tags and never start audio. Title/artist/album still go out.
	// Cover for those tracks stays on the websocket snapshot.
	maxVorbisPictureBytes = 8 * 1024
)

// vorbisPicture encodes album art as a base64 FLAC picture block for
// OpusTags METADATA_BLOCK_PICTURE. The picture structure comes from
// flacpicture; FFmpeg writes it into the Ogg comment header.
func vorbisPicture(art *Artwork) string {
	if art == nil || len(art.Data) == 0 {
		return ""
	}
	mime := art.MimeType
	if mime == "" {
		mime = http.DetectContentType(art.Data)
	}
	if i := strings.IndexByte(mime, ';'); i >= 0 {
		mime = mime[:i]
	}
	pic, err := flacpicture.NewFromImageData(
		flacpicture.PictureTypeFrontCover,
		"Front cover",
		art.Data,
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
