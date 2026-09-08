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
	date := source.Date
	if date == "" && source.Year > 0 {
		date = strconv.Itoa(source.Year)
	}
	if date != "" {
		tag.SetYear(date)
	}
	addTextFrame(tag, "TCOM", source.Composer)
	addTextFrame(tag, "TPE2", source.AlbumArtist)
	addTextFrame(tag, "TCOP", source.Copyright)
	track := source.Track
	if track == "" && source.TrackNumber > 0 {
		track = strconv.Itoa(source.TrackNumber)
	}
	addTextFrame(tag, "TRCK", track)
	disc := source.Disc
	if disc == "" && source.DiscNumber > 0 {
		disc = strconv.Itoa(source.DiscNumber)
	}
	addTextFrame(tag, "TPOS", disc)
	if length := source.PlayableDuration(); length > 0 {
		addTextFrame(tag, "TLEN", strconv.FormatInt(length.Milliseconds(), 10))
	}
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

func id3Empty(source *ffmpeg.Metadata) bool {
	if source.Title != "" || source.Artist != "" || source.Album != "" ||
		source.AlbumArtist != "" || source.Composer != "" || source.Genre != "" ||
		source.Date != "" || source.Copyright != "" || source.Track != "" ||
		source.Disc != "" || source.Year > 0 || source.TrackNumber > 0 ||
		source.DiscNumber > 0 || source.PlayableDuration() > 0 {
		return false
	}
	return source.Artwork == nil || len(source.Artwork.Data) == 0
}

func addTextFrame(tag *id3v2.Tag, id, text string) {
	if text == "" || id == "" {
		return
	}
	tag.AddTextFrame(id, id3v2.EncodingUTF8, text)
}
