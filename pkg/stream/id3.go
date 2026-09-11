package stream

import (
	"bytes"
	"fmt"
	"net/http"
	"strings"

	"github.com/bogem/id3v2/v2"

	"github.com/jgilman1337/goradio/pkg/ffmpeg"
)

// EncodeID3v2 writes listener-facing fields from Metadata as an ID3v2.4
// preamble for MP3 and AAC. Empty fields are omitted. Path, silence, and
// other non-tag Metadata fields are not written. The result is nil when
// there is nothing to write.
func EncodeID3v2(source *ffmpeg.Metadata, positionMS int64) []byte {
	if source == nil || id3Empty(source) {
		return nil
	}
	metadata := NewListenerMetadata(source, positionMS)

	tag := id3v2.NewEmptyTag()
	tag.SetVersion(4)
	marshalID3Fields(tag, metadata, positionMS >= 0)
	if metadata.artwork != nil && len(metadata.artwork.Data) > 0 {
		mime := metadata.artwork.MimeType
		if mime == "" {
			mime = http.DetectContentType(metadata.artwork.Data)
		}
		if i := strings.IndexByte(mime, ';'); i >= 0 {
			mime = mime[:i]
		}
		tag.AddAttachedPicture(id3v2.PictureFrame{
			Encoding:    id3v2.EncodingUTF8,
			MimeType:    mime,
			PictureType: id3v2.PTFrontCover,
			Description: "Front cover",
			Picture:     metadata.artwork.Data,
		})
	}

	var buf bytes.Buffer
	if _, err := tag.WriteTo(&buf); err != nil {
		return nil
	}
	return buf.Bytes()
}

// marshalID3Fields maps canonical metadata keys to ID3 frame forms.
func marshalID3Fields(tag *id3v2.Tag, metadata ListenerMetadata, firstFrame bool) {
	for key, raw := range metadata.marshalMap(firstFrame) {
		value := fmt.Sprint(raw)
		switch key {
		case "TITLE":
			tag.SetTitle(value)
		case "ARTIST":
			tag.SetArtist(value)
		case "ALBUM":
			tag.SetAlbum(value)
		case "GENRE":
			tag.SetGenre(value)
		case "DATE":
			tag.SetYear(value)
		case "TRACKNUMBER":
			addTextFrame(tag, "TRCK", value)
		case "DURATION":
			addTextFrame(tag, "TLEN", value)
			addUserDefinedTextFrame(tag, key, value)
		case "FILENAME", "PATH", "DURATION_MS":
			addUserDefinedTextFrame(tag, key, value)
		}
	}
	if firstFrame {
		if value, ok := metadata.marshalMap(true)["POSITION_MS"]; ok {
			addUserDefinedTextFrame(tag, "POSITION_MS", fmt.Sprint(value))
		}
	}
}

// id3Empty reports whether Metadata has no listener-facing tag or cover
// art, so EncodeID3v2 can skip writing a preamble.
func id3Empty(source *ffmpeg.Metadata) bool {
	if source.Title != "" || source.Artist != "" || source.Album != "" ||
		source.Genre != "" || source.Year > 0 || source.TrackNumber > 0 ||
		source.PlayableDuration() > 0 {
		return false
	}
	return source.Artwork == nil || len(source.Artwork.Data) == 0
}

// addTextFrame writes a UTF-8 text frame when both the frame id and value
// are present. Empty values are omitted so the tag stays small.
func addTextFrame(tag *id3v2.Tag, id, text string) {
	if text == "" || id == "" {
		return
	}
	tag.AddTextFrame(id, id3v2.EncodingUTF8, text)
}

// addUserDefinedTextFrame writes a UTF-8 TXXX frame when both its description
// and value are present.
func addUserDefinedTextFrame(tag *id3v2.Tag, description, value string) {
	if description == "" || value == "" {
		return
	}
	tag.AddUserDefinedTextFrame(id3v2.UserDefinedTextFrame{
		Encoding:    id3v2.EncodingUTF8,
		Description: description,
		Value:       value,
	})
}
