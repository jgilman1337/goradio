package ffmpeg

import (
	"testing"

	ffprobe "gopkg.in/vansante/go-ffprobe.v2"
)

// TestApplyListenerTagsWhitelistsProbeFields checks that listener-facing tags
// are copied and parsed while encoder/container keys are ignored.
func TestApplyListenerTagsWhitelistsProbeFields(t *testing.T) {
	metadata := &Metadata{}
	applyListenerTags(metadata, ffprobe.Tags{
		"title":             "O, Meile",
		"artist":            "Linksmučiai",
		"album":             "Duokim Gazo",
		"album_artist":      "Linksmučiai",
		"composer":          "Anon",
		"genre":             "Folk",
		"copyright":         "2012 Example",
		"date":              "2012-03-01",
		"track":             "8/13",
		"disc":              "1/1",
		"encoder":           "Lavf61",
		"major_brand":       "M4A",
		"sort_album":        "Duokim",
		"compatible_brands": "isom",
	})

	if metadata.Title != "O, Meile" || metadata.Artist != "Linksmučiai" || metadata.Album != "Duokim Gazo" {
		t.Fatalf("core tags = %+v", metadata)
	}
	if metadata.AlbumArtist != "Linksmučiai" || metadata.Composer != "Anon" || metadata.Genre != "Folk" {
		t.Fatalf("extra tags = %+v", metadata)
	}
	if metadata.Copyright != "2012 Example" || metadata.Date != "2012-03-01" {
		t.Fatalf("date/copyright = %+v", metadata)
	}
	if metadata.Track != "8/13" || metadata.TrackNumber != 8 {
		t.Fatalf("track = %q / %d", metadata.Track, metadata.TrackNumber)
	}
	if metadata.Disc != "1/1" || metadata.DiscNumber != 1 {
		t.Fatalf("disc = %q / %d", metadata.Disc, metadata.DiscNumber)
	}
	if metadata.Year != 2012 {
		t.Fatalf("year = %d, want 2012", metadata.Year)
	}
}

// TestApplyListenerTagsIgnoresEncoderJunk checks that encoder and container
// tags never become listener-facing Metadata fields.
func TestApplyListenerTagsIgnoresEncoderJunk(t *testing.T) {
	metadata := &Metadata{}
	applyListenerTags(metadata, ffprobe.Tags{
		"ENCODER":          "Lavf61.1.100",
		"vendor_id":        "Lavf",
		"handler_name":     "Core Media Audio",
		"creation_time":    "2020-01-01",
		"language":         "eng",
		"sort_artist":      "Links",
		"compilation":      "1",
		"gapless_playback": "0",
	})
	if metadata.Title != "" || metadata.Artist != "" || metadata.Date != "" {
		t.Fatalf("encoder/container tags leaked into metadata: %+v", metadata)
	}
}

// TestApplyListenerTagsFillsEmptyFromSecondMap checks that a later tag map
// fills empty fields without overwriting values from the first map.
func TestApplyListenerTagsFillsEmptyFromSecondMap(t *testing.T) {
	metadata := &Metadata{}
	applyListenerTags(metadata, ffprobe.Tags{"title": "Format Title"})
	applyListenerTags(metadata, ffprobe.Tags{
		"title":    "Stream Title",
		"composer": "From Stream",
	})
	if metadata.Title != "Format Title" {
		t.Fatalf("title = %q, want format tag to win", metadata.Title)
	}
	if metadata.Composer != "From Stream" {
		t.Fatalf("composer = %q, want stream fill-in", metadata.Composer)
	}
}
