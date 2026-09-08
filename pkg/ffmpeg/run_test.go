package ffmpeg

import (
	"strings"
	"testing"
)

// TestFormatCompiledCommandOmitsVorbisPicture checks that debug command
// strings redact METADATA_BLOCK_PICTURE payloads while keeping other tags.
func TestFormatCompiledCommandOmitsVorbisPicture(t *testing.T) {
	got := formatCompiledCommand("ffmpeg", []string{
		"-metadata",
		"title=Song",
		"-metadata",
		"METADATA_BLOCK_PICTURE=" + strings.Repeat("A", 4096),
	})
	if strings.Contains(got, strings.Repeat("A", 8)) {
		t.Fatal("compiled command log must not include cover-art bytes")
	}
	if !strings.Contains(got, "METADATA_BLOCK_PICTURE=<omitted>") {
		t.Fatalf("command = %q, want redacted picture metadata", got)
	}
	if !strings.Contains(got, "title=Song") {
		t.Fatalf("command = %q, want other metadata kept", got)
	}
}
