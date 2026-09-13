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
