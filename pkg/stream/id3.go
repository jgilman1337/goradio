package stream

import (
	"bytes"
	"net/http"
	"strconv"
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

	tag := id3v2.NewEmptyTag()
	tag.SetVersion(4)
	if source.Title != "" {
		tag.SetTitle(source.Title)
	}
	if source.Artist != "" {
		tag.SetArtist(source.Artist)
	}
	if source.Album != "" {
		tag.SetAlbum(source.Album)
	}
	if source.Genre != "" {
		tag.SetGenre(source.Genre)
	}
	if source.Year > 0 {
		tag.SetYear(strconv.Itoa(source.Year))
	}
	if source.TrackNumber > 0 {
		addTextFrame(tag, "TRCK", strconv.Itoa(source.TrackNumber))
	}
	addUserDefinedTextFrame(tag, "FILENAME", source.Filename)
	addUserDefinedTextFrame(tag, "PATH", source.Path)
	if source.Artwork != nil {
		addUserDefinedTextFrame(tag, "ARTWORK_WIDTH", strconv.Itoa(source.Artwork.Width))
		addUserDefinedTextFrame(tag, "ARTWORK_HEIGHT", strconv.Itoa(source.Artwork.Height))
		addUserDefinedTextFrame(tag, "ARTWORK_SIZE", strconv.Itoa(len(source.Artwork.Data)))
	}
	if length := source.PlayableDuration(); length > 0 {
		// TLEN and DURATION_MS are the audible length after leading and
		// trailing silence, not the source file duration.
		ms := strconv.FormatInt(length.Milliseconds(), 10)
		addTextFrame(tag, "TLEN", ms)
		tag.AddUserDefinedTextFrame(id3v2.UserDefinedTextFrame{
			Encoding:    id3v2.EncodingUTF8,
			Description: "DURATION_MS",
			Value:       ms,
		})
	}
	// POSITION_MS is a TXXX frame so a late joiner can sync the now-playing
	// clock without rewriting already-connected clients' streams.
	if positionMS >= 0 {
		tag.AddUserDefinedTextFrame(id3v2.UserDefinedTextFrame{
			Encoding:    id3v2.EncodingUTF8,
			Description: "POSITION_MS",
			Value:       strconv.FormatInt(positionMS, 10),
		})
	}
	if source.Artwork != nil && len(source.Artwork.Data) > 0 {
		mime := source.Artwork.MimeType
		if mime == "" {
			mime = http.DetectContentType(source.Artwork.Data)
		}
		if i := strings.IndexByte(mime, ';'); i >= 0 {
			mime = mime[:i]
		}
		tag.AddAttachedPicture(id3v2.PictureFrame{
			Encoding:    id3v2.EncodingUTF8,
			MimeType:    mime,
			PictureType: id3v2.PTFrontCover,
			Description: "Front cover",
			Picture:     source.Artwork.Data,
		})
	}

	var buf bytes.Buffer
	if _, err := tag.WriteTo(&buf); err != nil {
		return nil
	}
	return buf.Bytes()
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
