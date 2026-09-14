package stream

import (
	"testing"

	"github.com/mccoyst/ogg"
)

// TestRebaseOpusGranulesStartsLateJoinAtZero verifies a mid-song page is
// rewritten so this listener's timeline begins at granule 0.
func TestRebaseOpusGranulesStartsLateJoinAtZero(t *testing.T) {
	first := makeOggPage(0, 1920000, 1, 2, []byte("audio-a"))
	second := makeOggPage(0, 1920960, 1, 3, []byte("audio-b"))
	clock := &opusJoinClock{}
	got := rebaseOpusGranules(concat(first, second), clock)

	pages := decodeAllPages(t, got)
	if len(pages) != 2 {
		t.Fatalf("pages = %d, want 2", len(pages))
	}
	if pages[0].Granule != 0 {
		t.Fatalf("first granule = %d, want 0", pages[0].Granule)
	}
	if pages[1].Granule != 960 {
		t.Fatalf("second granule = %d, want 960", pages[1].Granule)
	}
}

// TestRebaseOpusGranulesResetsOriginOnBOS verifies a new identification page
// does not keep the previous song's origin.
func TestRebaseOpusGranulesResetsOriginOnBOS(t *testing.T) {
	late := makeOggPage(0, 48000, 1, 2, []byte("old"))
	bos := makeOggPage(ogg.BOS, 0, 2, 0, []byte("OpusHead............"))
	next := makeOggPage(0, 960, 2, 2, []byte("new"))
	clock := &opusJoinClock{}
	got := rebaseOpusGranules(concat(late, bos, next), clock)

	pages := decodeAllPages(t, got)
	if len(pages) != 3 {
		t.Fatalf("pages = %d, want 3", len(pages))
	}
	if pages[0].Granule != 0 {
		t.Fatalf("late join granule = %d, want 0", pages[0].Granule)
	}
	if pages[2].Granule != 0 {
		t.Fatalf("next-song granule = %d, want 0 (new origin)", pages[2].Granule)
	}
}

// TestRebaseOpusGranulesStripsEmptyEOS verifies empty EOS pages never reach
// the browser on a continuous /listen body.
func TestRebaseOpusGranulesStripsEmptyEOS(t *testing.T) {
	audio := makeOggPage(0, 960, 1, 2, []byte("audio"))
	eos := makeOggPage(ogg.EOS, 1920, 1, 3, []byte(""))
	clock := &opusJoinClock{}
	got := rebaseOpusGranules(concat(audio, eos), clock)
	pages := decodeAllPages(t, got)
	if len(pages) != 1 {
		t.Fatalf("pages = %d, want 1 (empty EOS stripped)", len(pages))
	}
	if pages[0].Type&ogg.EOS != 0 {
		t.Fatal("EOS page was forwarded")
	}
}

// TestRebaseOpusGranulesLeavesHeaderPagesAlone verifies granule-0 pages are
// not rewritten before the first audio page.
func TestRebaseOpusGranulesLeavesHeaderPagesAlone(t *testing.T) {
	id := makeOggPage(ogg.BOS, 0, 1, 0, []byte("OpusHead............"))
	tags := makeOggPage(0, 0, 1, 1, []byte("OpusTags"))
	clock := &opusJoinClock{}
	got := rebaseOpusGranules(concat(id, tags), clock)
	if string(got) != string(concat(id, tags)) {
		t.Fatal("header pages should be unchanged")
	}
	if clock.set {
		t.Fatal("origin should wait for an audio page")
	}
}

// decodeAllPages returns every complete Ogg page in buf.
func decodeAllPages(t *testing.T, buf []byte) []ogg.Page {
	t.Helper()
	var pages []ogg.Page
	rest := buf
	// Consume every complete page; tests feed only whole captures.
	for len(rest) > 0 {
		in := &sliceReader{b: rest}
		page, err := ogg.NewDecoder(in).Decode()
		if err != nil {
			t.Fatalf("decode: %v", err)
		}
		pages = append(pages, page)
		rest = rest[in.n:]
	}
	return pages
}
