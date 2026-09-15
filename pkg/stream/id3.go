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
func EncodeID3v2(source *ffmpeg.Metadata, position int64) []byte {
	return encodeID3v2(source, position, true)
}

// EncodeID3v2Live writes the same tag as EncodeID3v2 without TLEN, DURATION,
// or APIC. Progressive HTTP players treat a cover-art tag plus a short MPEG
// burst as a complete file and stop at the first song.
func EncodeID3v2Live(source *ffmpeg.Metadata, position int64) []byte {
	return encodeID3v2(source, position, false)
}

// encodeID3v2 builds an ID3v2.4 tag. includeDuration writes TLEN when true.
func encodeID3v2(source *ffmpeg.Metadata, position int64, includeDuration bool) []byte {
	if source == nil || id3Empty(source) {
		return nil
	}
	metadata := NewListenerMetadata(source, position)

	tag := id3v2.NewEmptyTag()
	tag.SetVersion(4)
	marshalID3Fields(tag, metadata, position >= 0, includeDuration)
	// Live Icecast intros must not embed cover art. A 200KB APIC plus a
	// leftover MPEG burst looks like a complete file and HTML5 fires ended.
	if includeDuration && metadata.artwork != nil && len(metadata.artwork.Data) > 0 {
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

// stripLeadingID3 removes complete ID3v2 tags from the start of p.
// leftover is an incomplete tag that must be prepended to the next chunk.
func stripLeadingID3(p []byte) (audio, leftover []byte) {
	for {
		if len(p) < 3 || p[0] != 'I' || p[1] != 'D' || p[2] != '3' {
			return p, nil
		}
		if len(p) < 10 {
			return nil, append([]byte(nil), p...)
		}
		size := int(p[6]&0x7f)<<21 | int(p[7]&0x7f)<<14 | int(p[8]&0x7f)<<7 | int(p[9]&0x7f)
		n := 10 + size
		if n > len(p) {
			return nil, append([]byte(nil), p...)
		}
		p = p[n:]
	}
}

// marshalID3Fields maps canonical metadata keys to ID3 frame forms.
func marshalID3Fields(tag *id3v2.Tag, metadata ListenerMetadata, firstFrame bool, includeDuration bool) {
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
			if !includeDuration {
				continue
			}
			addTextFrame(tag, "TLEN", value)
			addUserDefinedTextFrame(tag, key, value)
		case "FILENAME", "PATH":
			addUserDefinedTextFrame(tag, key, value)
		}
	}
	if firstFrame {
		if value, ok := metadata.marshalMap(true)["POSITION"]; ok {
			addUserDefinedTextFrame(tag, "POSITION", fmt.Sprint(value))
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
