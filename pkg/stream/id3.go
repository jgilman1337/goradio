package stream

import (
	"bytes"
	"net/http"
	"strconv"
	"strings"

	"github.com/bogem/id3v2/v2"
)

// ID3Tag is the listener-facing ID3v2.4 payload for MP3 and AAC preambles.
type ID3Tag struct {
	Title       string
	Artist      string
	Album       string
	AlbumArtist string
	Composer    string
	Genre       string
	Date        string
	Copyright   string
	Track       string
	Disc        string
	LengthMS    int64
	Picture     []byte
	PictureMIME string
}

func (t ID3Tag) empty() bool {
	return t.Title == "" && t.Artist == "" && t.Album == "" &&
		t.AlbumArtist == "" && t.Composer == "" && t.Genre == "" &&
		t.Date == "" && t.Copyright == "" && t.Track == "" && t.Disc == "" &&
		t.LengthMS <= 0 && len(t.Picture) == 0
}

// EncodeID3v2 writes listener-facing text frames and optional front-cover
// APIC as an ID3v2.4 tag. Icecast-style MP3 and AAC players read these
// frames from the bitstream. Empty fields are omitted. The result is nil
// when there is nothing to write.
func EncodeID3v2(fields ID3Tag) []byte {
	if fields.empty() {
		return nil
	}

	tag := id3v2.NewEmptyTag()
	tag.SetVersion(4)
	if fields.Title != "" {
		tag.SetTitle(fields.Title)
	}
	if fields.Artist != "" {
		tag.SetArtist(fields.Artist)
	}
	if fields.Album != "" {
		tag.SetAlbum(fields.Album)
	}
	if fields.Genre != "" {
		tag.SetGenre(fields.Genre)
	}
	if fields.Date != "" {
		tag.SetYear(fields.Date)
	}
	addTextFrame(tag, tag.CommonID("Composer"), fields.Composer)
	addTextFrame(tag, tag.CommonID("Band/Orchestra/Accompaniment"), fields.AlbumArtist)
	addTextFrame(tag, tag.CommonID("Copyright message"), fields.Copyright)
	addTextFrame(tag, tag.CommonID("Track number/Position in set"), fields.Track)
	addTextFrame(tag, tag.CommonID("Part of a set"), fields.Disc)
	if fields.LengthMS > 0 {
		addTextFrame(tag, tag.CommonID("Length"), strconv.FormatInt(fields.LengthMS, 10))
	}
	if len(fields.Picture) > 0 {
		mime := fields.PictureMIME
		if mime == "" {
			mime = http.DetectContentType(fields.Picture)
		}
		if i := strings.IndexByte(mime, ';'); i >= 0 {
			mime = mime[:i]
		}
		tag.AddAttachedPicture(id3v2.PictureFrame{
			Encoding:    id3v2.EncodingUTF8,
			MimeType:    mime,
			PictureType: id3v2.PTFrontCover,
			Description: "Front cover",
			Picture:     fields.Picture,
		})
	}

	var buf bytes.Buffer
	if _, err := tag.WriteTo(&buf); err != nil {
		return nil
	}
	return buf.Bytes()
}

func addTextFrame(tag *id3v2.Tag, id, text string) {
	if text == "" || id == "" {
		return
	}
	tag.AddTextFrame(id, id3v2.EncodingUTF8, text)
}
