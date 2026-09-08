package stream

import (
	"bytes"
	"net/http"
	"strings"

	"github.com/bogem/id3v2/v2"
)

// EncodeID3v2 writes TITLE, ARTIST, ALBUM, and optional front-cover APIC
// as an ID3v2.4 tag. Icecast-style MP3 and AAC players read these frames
// from the bitstream. Empty fields are omitted. The result is nil when
// there is nothing to write.
func EncodeID3v2(title, artist, album string, picture []byte, mimeType string) []byte {
	if title == "" && artist == "" && album == "" && len(picture) == 0 {
		return nil
	}

	tag := id3v2.NewEmptyTag()
	tag.SetVersion(4)
	if title != "" {
		tag.SetTitle(title)
	}
	if artist != "" {
		tag.SetArtist(artist)
	}
	if album != "" {
		tag.SetAlbum(album)
	}
	if len(picture) > 0 {
		mime := mimeType
		if mime == "" {
			mime = http.DetectContentType(picture)
		}
		if i := strings.IndexByte(mime, ';'); i >= 0 {
			mime = mime[:i]
		}
		tag.AddAttachedPicture(id3v2.PictureFrame{
			Encoding:    id3v2.EncodingUTF8,
			MimeType:    mime,
			PictureType: id3v2.PTFrontCover,
			Description: "Front cover",
			Picture:     picture,
		})
	}

	var buf bytes.Buffer
	if _, err := tag.WriteTo(&buf); err != nil {
		return nil
	}
	return buf.Bytes()
}
