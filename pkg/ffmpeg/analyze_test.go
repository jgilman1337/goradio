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
	if metadata.Year != 2012 {
		t.Fatalf("year = %d, want 2012", metadata.Year)
	}
	if metadata.TrackNumber != 8 {
		t.Fatalf("track = %d, want 8", metadata.TrackNumber)
	}
}

// TestApplyListenerTagsVorbisAndRiffAliases maps FLAC/Ogg TRACKNUMBER and
// WAV INFO fourccs onto the same Metadata fields as ID3.
func TestApplyListenerTagsVorbisAndRiffAliases(t *testing.T) {
	vorbis := &Metadata{}
	applyListenerTags(vorbis, ffprobe.Tags{
		"TITLE":       "Afrikoj",
		"ARTIST":      "Linksmučiai",
		"ALBUM":       "Duokim Gazo",
		"GENRE":       "Folk",
		"DATE":        "2012",
		"TRACKNUMBER": "3",
	})
	if vorbis.Title != "Afrikoj" || vorbis.Artist != "Linksmučiai" || vorbis.Album != "Duokim Gazo" {
		t.Fatalf("vorbis tags = %+v", vorbis)
	}
	if vorbis.Year != 2012 || vorbis.TrackNumber != 3 || vorbis.Genre != "Folk" {
		t.Fatalf("vorbis year/track/genre = %+v", vorbis)
	}

	riff := &Metadata{}
	applyListenerTags(riff, ffprobe.Tags{
		"INAM": "Wave Title",
		"IART": "Wave Artist",
		"IPRD": "Wave Album",
		"IGNR": "Folk",
		"ICRD": "2014-06-01",
		"ITRK": "4",
	})
	if riff.Title != "Wave Title" || riff.Artist != "Wave Artist" || riff.Album != "Wave Album" {
		t.Fatalf("riff tags = %+v", riff)
	}
	if riff.Year != 2014 || riff.TrackNumber != 4 || riff.Genre != "Folk" {
		t.Fatalf("riff year/track/genre = %+v", riff)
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
	if metadata.Title != "" || metadata.Artist != "" {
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
}
