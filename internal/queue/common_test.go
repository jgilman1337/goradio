package queue

import "testing"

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
