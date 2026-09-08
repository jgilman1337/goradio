package stream

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"testing"

	"github.com/bogem/id3v2/v2"
	"github.com/mccoyst/ogg"
)

func TestEncodeID3v2RoundTrip(t *testing.T) {
	raw := EncodeID3v2(ID3Tag{
		Title:       "O, Meile",
		Artist:      "Linksmučiai",
		Album:       "Duokim Gazo",
		AlbumArtist: "Linksmučiai",
		Composer:    "Anon",
		Genre:       "Folk",
		Date:        "2012",
		Copyright:   "2012 Example",
		Track:       "8/13",
		Disc:        "1/1",
		LengthMS:    180000,
	})
	if len(raw) == 0 {
		t.Fatal("expected ID3 tag bytes")
	}

	tag, err := id3v2.ParseReader(bytes.NewReader(raw), id3v2.Options{Parse: true})
	if err != nil {
		t.Fatalf("ParseReader: %v", err)
	}
	if tag.Title() != "O, Meile" || tag.Artist() != "Linksmučiai" || tag.Album() != "Duokim Gazo" {
		t.Fatalf("got title=%q artist=%q album=%q", tag.Title(), tag.Artist(), tag.Album())
	}
	if tag.Genre() != "Folk" {
		t.Fatalf("genre = %q, want Folk", tag.Genre())
	}
	gotTrack := textFrame(t, tag, tag.CommonID("Track number/Position in set"))
	if gotTrack != "8/13" {
		t.Fatalf("track = %q, want 8/13", gotTrack)
	}
	gotComposer := textFrame(t, tag, tag.CommonID("Composer"))
	if gotComposer != "Anon" {
		t.Fatalf("composer = %q, want Anon", gotComposer)
	}
	gotLen := textFrame(t, tag, tag.CommonID("Length"))
	if gotLen != "180000" {
		t.Fatalf("length = %q, want 180000", gotLen)
	}
}

func TestEncodeID3v2IncludesFrontCover(t *testing.T) {
	pic := tinyJPEG(t)
	raw := EncodeID3v2(ID3Tag{
		Title:       "O, Meile",
		Artist:      "Linksmučiai",
		Album:       "Duokim Gazo",
		Picture:     pic,
		PictureMIME: "image/jpeg",
	})
	tag, err := id3v2.ParseReader(bytes.NewReader(raw), id3v2.Options{Parse: true})
	if err != nil {
		t.Fatalf("ParseReader: %v", err)
	}
	frame, ok := tag.GetLastFrame(tag.CommonID("Attached picture")).(id3v2.PictureFrame)
	if !ok {
		t.Fatal("expected APIC frame")
	}
	if frame.PictureType != id3v2.PTFrontCover {
		t.Fatalf("picture type = %d, want front cover", frame.PictureType)
	}
	if !bytes.Equal(frame.Picture, pic) {
		t.Fatalf("picture bytes = %d, want %d", len(frame.Picture), len(pic))
	}
}

func TestOpusEndOfStreamUsesOggEncoder(t *testing.T) {
	id := makeOggPage(ogg.BOS, 0, 7, 0, []byte("OpusHead............"))
	tags := makeOggPage(0, 0, 7, 1, []byte("OpusTags"))
	p := NewOpusPreamble()
	p.Feed(concat(id, tags, makeOggPage(0, 960, 7, 2, []byte("audio"))))

	eos := p.EndOfStream()
	if len(eos) == 0 {
		t.Fatal("expected EOS page")
	}
	page, err := ogg.NewDecoder(&sliceReader{b: eos}).Decode()
	if err != nil {
		t.Fatalf("decode EOS: %v", err)
	}
	if page.Type&ogg.EOS == 0 {
		t.Fatalf("page type = %d, want EOS", page.Type)
	}
	if page.Serial != 7 {
		t.Fatalf("serial = %d, want 7", page.Serial)
	}
}

func textFrame(t *testing.T, tag *id3v2.Tag, id string) string {
	t.Helper()
	frame, ok := tag.GetLastFrame(id).(id3v2.TextFrame)
	if !ok {
		t.Fatalf("missing text frame %s", id)
	}
	return frame.Text
}

func tinyJPEG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{R: 200, A: 255})
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 80}); err != nil {
		t.Fatalf("jpeg: %v", err)
	}
	return buf.Bytes()
}
