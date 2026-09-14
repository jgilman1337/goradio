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

// TestRebaseOpusGranulesContinuesTimelineOnBOS verifies a connected listener
// keeps one monotonic granule timeline across chained logical bitstreams.
func TestRebaseOpusGranulesContinuesTimelineOnBOS(t *testing.T) {
	first := makeOggPage(0, 960, 1, 2, []byte("audio-a"))
	second := makeOggPage(0, 1920, 1, 3, []byte("audio-b"))
	bos := makeOggPage(ogg.BOS, 0, 2, 0, []byte("OpusHead............"))
	next := makeOggPage(0, 960, 2, 2, []byte("new"))
	clock := &opusJoinClock{}
	got := rebaseOpusGranules(concat(first, second, bos, next), clock)

	pages := decodeAllPages(t, got)
	if len(pages) != 4 {
		t.Fatalf("pages = %d, want 4", len(pages))
	}
	if pages[1].Granule != 960 {
		t.Fatalf("first-song granule = %d, want 960", pages[1].Granule)
	}
	if pages[3].Granule != 1920 {
		t.Fatalf("next-song granule = %d, want 1920 (continuous after 960)", pages[3].Granule)
	}
}

// TestRebaseOpusGranulesLateJoinMidSongStartsAtZero verifies a listener who
// joins on the second song still starts at granule zero.
func TestRebaseOpusGranulesLateJoinMidSongStartsAtZero(t *testing.T) {
	bos := makeOggPage(ogg.BOS, 0, 2, 0, []byte("OpusHead............"))
	late := makeOggPage(0, 48000, 2, 2, []byte("old"))
	clock := &opusJoinClock{}
	got := rebaseOpusGranules(concat(bos, late), clock)

	pages := decodeAllPages(t, got)
	if len(pages) != 2 {
		t.Fatalf("pages = %d, want 2", len(pages))
	}
	if pages[1].Granule != 0 {
		t.Fatalf("late join granule = %d, want 0", pages[1].Granule)
	}
}

// TestRebaseOpusGranulesDoesNotDuplicateLastGranule verifies the first audio
// page of a new song is strictly after the previous song's last granule.
func TestRebaseOpusGranulesDoesNotDuplicateLastGranule(t *testing.T) {
	first := makeOggPage(0, 960, 1, 2, []byte("audio-a"))
	last := makeOggPage(0, 1920, 1, 3, []byte("audio-b"))
	bos := makeOggPage(ogg.BOS, 0, 2, 0, []byte("OpusHead............"))
	next := makeOggPage(0, 960, 2, 2, []byte("new"))
	clock := &opusJoinClock{}
	got := rebaseOpusGranules(concat(first, last, bos, next), clock)

	pages := decodeAllPages(t, got)
	if len(pages) != 4 {
		t.Fatalf("pages = %d, want 4", len(pages))
	}
	if pages[1].Granule != 960 {
		t.Fatalf("last song granule = %d, want 960", pages[1].Granule)
	}
	if pages[3].Granule <= pages[1].Granule {
		t.Fatalf("next song granule %d must be after %d", pages[3].Granule, pages[1].Granule)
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
