package stream

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"testing"
	"time"

	"github.com/bogem/id3v2/v2"
	"github.com/jgilman1337/goradio/pkg/ffmpeg"
	"github.com/mccoyst/ogg"
)

// TestEncodeID3v2RoundTrip verifies listener-facing Metadata fields survive
// EncodeID3v2 and ParseReader, including POSITION_MS as TXXX.
func TestEncodeID3v2RoundTrip(t *testing.T) {
	raw := EncodeID3v2(&ffmpeg.Metadata{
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
		Duration:    180 * time.Second,
	}, 90000)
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
	gotTrack := textFrame(t, tag, "TRCK")
	if gotTrack != "8/13" {
		t.Fatalf("track = %q, want 8/13", gotTrack)
	}
	gotComposer := textFrame(t, tag, "TCOM")
	if gotComposer != "Anon" {
		t.Fatalf("composer = %q, want Anon", gotComposer)
	}
	gotLen := textFrame(t, tag, "TLEN")
	if gotLen != "180000" {
		t.Fatalf("length = %q, want 180000", gotLen)
	}
	if gotMS := txxxValue(t, tag, "DURATION_MS"); gotMS != "180000" {
		t.Fatalf("DURATION_MS = %q, want 180000", gotMS)
	}
	pos, ok := tag.GetLastFrame("TXXX").(id3v2.UserDefinedTextFrame)
	if !ok || pos.Description != "POSITION_MS" || pos.Value != "90000" {
		t.Fatalf("POSITION_MS = %+v", pos)
	}
}

// TestEncodeID3v2UsesPlayableDuration writes TLEN and DURATION_MS as the
// audible window after leading and trailing silence, not the file length.
func TestEncodeID3v2UsesPlayableDuration(t *testing.T) {
	raw := EncodeID3v2(&ffmpeg.Metadata{
		Title:    "O, Meile",
		Duration: 180 * time.Second,
		Silence: &ffmpeg.Silence{
			SilenceStart: 2 * time.Second,
			SilenceEnd:   50 * time.Second,
		},
	}, -1)
	if len(raw) == 0 {
		t.Fatal("expected ID3 tag bytes")
	}
	tag, err := id3v2.ParseReader(bytes.NewReader(raw), id3v2.Options{Parse: true})
	if err != nil {
		t.Fatalf("ParseReader: %v", err)
	}
	if got := textFrame(t, tag, "TLEN"); got != "48000" {
		t.Fatalf("TLEN = %q, want 48000", got)
	}
	if got := txxxValue(t, tag, "DURATION_MS"); got != "48000" {
		t.Fatalf("DURATION_MS = %q, want 48000", got)
	}
}

// TestEncodeID3v2IncludesFrontCover verifies APIC is written as a front-cover
// picture with the original JPEG bytes.
func TestEncodeID3v2IncludesFrontCover(t *testing.T) {
	pic := tinyJPEG(t)
	raw := EncodeID3v2(&ffmpeg.Metadata{
		Title:   "O, Meile",
		Artist:  "Linksmučiai",
		Album:   "Duokim Gazo",
		Artwork: &ffmpeg.Artwork{Data: pic, MimeType: "image/jpeg"},
	}, -1)
	tag, err := id3v2.ParseReader(bytes.NewReader(raw), id3v2.Options{Parse: true})
	if err != nil {
		t.Fatalf("ParseReader: %v", err)
	}
	frame, ok := tag.GetLastFrame("APIC").(id3v2.PictureFrame)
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

// TestOpusEndOfStreamUsesOggEncoder verifies EndOfStream emits an EOS page
// with the serial collected from Feed.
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

// txxxValue returns the TXXX frame whose description matches name.
func txxxValue(t *testing.T, tag *id3v2.Tag, name string) string {
	t.Helper()
	for _, frame := range tag.GetFrames("TXXX") {
		user, ok := frame.(id3v2.UserDefinedTextFrame)
		if ok && user.Description == name {
			return user.Value
		}
	}
	t.Fatalf("missing TXXX %s", name)
	return ""
}

// textFrame returns the UTF-8 text of an ID3 frame or fails the test.
func textFrame(t *testing.T, tag *id3v2.Tag, id string) string {
	t.Helper()
	frame, ok := tag.GetLastFrame(id).(id3v2.TextFrame)
	if !ok {
		t.Fatalf("missing text frame %s", id)
	}
	return frame.Text
}

// tinyJPEG returns a 2×2 JPEG used as cover-art payload in ID3 tests.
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
