package queue

import "testing"

// TestPeekNextReturnsHeadWithoutDequeuing reads the first upcoming song only.
func TestPeekNextReturnsHeadWithoutDequeuing(t *testing.T) {
	q := New(Config{PrevQueueSize: 1, NextQueueSize: 2})
	q.NextSongs.TryWriteOne(&Song{Path: "first.mp3"})
	q.NextSongs.TryWriteOne(&Song{Path: "second.mp3"})

	got := q.PeekNext()
	if got == nil || got.Path != "first.mp3" {
		t.Fatalf("PeekNext() = %v, want first.mp3", got)
	}
	if q.NextSongs.Length() != 2 {
		t.Fatalf("next queue length = %d, want 2", q.NextSongs.Length())
	}
}

// TestIsAcceptedSongExtensionMatchesDiscoveryList accepts the library
// containers, including ones that are not station output codecs.
func TestIsAcceptedSongExtensionMatchesDiscoveryList(t *testing.T) {
	ok := []string{".aac", ".flac", ".m4a", ".mp3", ".ogg", ".opus", ".wav", ".wma", "FLAC", "Mp3"}
	for _, ext := range ok {
		if !IsAcceptedSongExtension(ext) {
			t.Fatalf("IsAcceptedSongExtension(%q) = false, want true", ext)
		}
	}
	// Station output mapping in pkg/atypes used to accept .oga and reject
	// flac/wav/wma. Discovery must not follow that list.
	if IsAcceptedSongExtension(".oga") {
		t.Fatal(".oga is not in AcceptedSongExtensions")
	}
	if IsAcceptedSongExtension("") {
		t.Fatal("empty extension is not a song")
	}
}

// TestMetadataFromFilenameSplitsArtistTitle parses "Artist - Title.ext"
// filenames into separate listener-facing fields.
func TestMetadataFromFilenameSplitsArtistTitle(t *testing.T) {
	artist, title := metadataFromFilename("Linksmuciai - Sauni naktele (www.viktoras.eu).mp3")
	if artist != "Linksmuciai" || title != "Sauni naktele (www.viktoras.eu)" {
		t.Fatalf("metadataFromFilename() = (%q, %q), want Linksmuciai / Sauni naktele (www.viktoras.eu)", artist, title)
	}
}

// TestMetadataFromFilenameStripsTrackNumberPrefix removes leading track numbers.
func TestMetadataFromFilenameStripsTrackNumberPrefix(t *testing.T) {
	artist, title := metadataFromFilename("07. Susitikom ir patikom.mp3")
	if artist != "" || title != "Susitikom ir patikom" {
		t.Fatalf("metadataFromFilename() = (%q, %q), want empty artist and Susitikom ir patikom", artist, title)
	}
}

// TestMetadataFromFilenameUsesTitleOnlyForSimpleNames keeps simple filenames as title.
func TestMetadataFromFilenameUsesTitleOnlyForSimpleNames(t *testing.T) {
	artist, title := metadataFromFilename("now.mp3")
	if artist != "" || title != "now" {
		t.Fatalf("metadataFromFilename() = (%q, %q), want empty artist and now", artist, title)
	}
}
