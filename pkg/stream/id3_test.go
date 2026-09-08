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
	raw := EncodeID3v2("O, Meile", "Linksmučiai", "Duokim Gazo", nil, "")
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
}

func TestEncodeID3v2IncludesFrontCover(t *testing.T) {
	pic := tinyJPEG(t)
	raw := EncodeID3v2("O, Meile", "Linksmučiai", "Duokim Gazo", pic, "image/jpeg")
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
