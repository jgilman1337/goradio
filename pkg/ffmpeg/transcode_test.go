package ffmpeg

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"strings"
	"testing"
	"time"

	"github.com/jgilman1337/goradio/pkg/atypes"
)

// TestTranscodeKwArgsUsesSSAndTo checks that playback bounds become -ss/-to
// and that the MP3 encoder, bitrate, sample rate, and tag-stripping flags
// are set for a typical station encode.
func TestTranscodeKwArgsUsesSSAndTo(t *testing.T) {
	source := &Metadata{
		Path:     "track.mp3",
		Duration: 180 * time.Second,
		Silence: &Silence{
			SilenceStart: time.Second,
			SilenceEnd:   170 * time.Second,
		},
	}
	kwargs, err := transcodeKwArgs(source, TranscodeOptions{
		Format:     atypes.FormatMP3,
		Bitrate:    atypes.Bitrate128,
		SampleRate: atypes.SampleRate44100,
	})
	if err != nil {
		t.Fatalf("transcodeKwArgs: %v", err)
	}

	if kwargs["ss"] != "1.000000" {
		t.Fatalf("ss = %v, want 1.000000", kwargs["ss"])
	}
	if kwargs["to"] != "170.000000" {
		t.Fatalf("to = %v, want 170.000000", kwargs["to"])
	}
	if _, ok := kwargs["t"]; ok {
		t.Fatal("expected -to, not -t")
	}
	if kwargs["c:a"] != "libmp3lame" {
		t.Fatalf("c:a = %v, want libmp3lame", kwargs["c:a"])
	}
	if kwargs["b:a"] != "128k" {
		t.Fatalf("b:a = %v, want 128k", kwargs["b:a"])
	}
	if kwargs["ar"] != 44100 {
		t.Fatalf("ar = %v, want 44100", kwargs["ar"])
	}
	if kwargs["f"] != "mp3" {
		t.Fatalf("f = %v, want mp3", kwargs["f"])
	}
	if kwargs["map_metadata"] != -1 {
		t.Fatalf("map_metadata = %v, want -1 (strip source tags)", kwargs["map_metadata"])
	}
	if kwargs["map_metadata:s:a"] != -1 {
		t.Fatalf("map_metadata:s:a = %v, want -1", kwargs["map_metadata:s:a"])
	}
	if kwargs["map_chapters"] != -1 {
		t.Fatalf("map_chapters = %v, want -1", kwargs["map_chapters"])
	}
	if kwargs["flags"] != "+bitexact" {
		t.Fatalf("flags = %v, want +bitexact", kwargs["flags"])
	}
	if kwargs["fflags"] != "+bitexact" {
		t.Fatalf("fflags = %v, want +bitexact", kwargs["fflags"])
	}
	meta, ok := kwargs["metadata"].([]string)
	if !ok {
		t.Fatalf("metadata = %v, want []string", kwargs["metadata"])
	}
	var duration, durationMS string
	for _, item := range meta {
		if strings.HasPrefix(item, "duration=") {
			duration = strings.TrimPrefix(item, "duration=")
		}
		if strings.HasPrefix(item, "duration_ms=") {
			durationMS = strings.TrimPrefix(item, "duration_ms=")
		}
	}
	if duration != "169.000000" {
		t.Fatalf("duration = %q, want 169.000000 (audible length after silence)", duration)
	}
	if durationMS != "169000" {
		t.Fatalf("duration_ms = %q, want 169000", durationMS)
	}
}

// TestSongMetadataArgsPlayableDurationForAllFormats writes duration_ms as
// the audible window for MP3, AAC, and Opus.
func TestSongMetadataArgsPlayableDurationForAllFormats(t *testing.T) {
	source := &Metadata{
		Duration: 180 * time.Second,
		Silence: &Silence{
			SilenceStart: 2 * time.Second,
			SilenceEnd:   50 * time.Second,
		},
	}
	for _, format := range []atypes.Format{atypes.FormatAAC, atypes.FormatMP3, atypes.FormatOPUS} {
		meta := songMetadataArgs(source, format)
		var duration, durationMS string
		for _, item := range meta {
			if strings.HasPrefix(item, "duration=") {
				duration = strings.TrimPrefix(item, "duration=")
			}
			if strings.HasPrefix(item, "duration_ms=") {
				durationMS = strings.TrimPrefix(item, "duration_ms=")
			}
		}
		if duration != "48.000000" {
			t.Fatalf("%s duration = %q, want 48.000000", format, duration)
		}
		if durationMS != "48000" {
			t.Fatalf("%s duration_ms = %q, want 48000", format, durationMS)
		}
	}
}

// TestTranscodeKwArgsWritesSongTags checks that Analyze fields are rewritten
// as FFmpeg metadata and that ID3v2 version 4 is used only for MP3.
func TestTranscodeKwArgsWritesSongTags(t *testing.T) {
	source := &Metadata{
		Path:        "track.mp3",
		Duration:    time.Minute,
		Title:       "O, Meile",
		Artist:      "Linksmučiai",
		Album:       "Duokim Gazo",
		Genre:       "Folk",
		Year:        2012,
		TrackNumber: 8,
	}
	mp3, err := transcodeKwArgs(source, TranscodeOptions{
		Format:     atypes.FormatMP3,
		Bitrate:    atypes.Bitrate128,
		SampleRate: atypes.SampleRate44100,
	})
	if err != nil {
		t.Fatalf("mp3: %v", err)
	}
	meta, ok := mp3["metadata"].([]string)
	if !ok {
		t.Fatalf("metadata = %v, want []string", mp3["metadata"])
	}
	want := []string{
		"title=O, Meile",
		"artist=Linksmučiai",
		"album=Duokim Gazo",
		"genre=Folk",
		"date=2012",
		"track=8",
		"duration=60.000000",
		"duration_ms=60000",
	}
	if len(meta) != len(want) {
		t.Fatalf("metadata = %v, want %v", meta, want)
	}
	for i := range want {
		if meta[i] != want[i] {
			t.Fatalf("metadata[%d] = %q, want %q", i, meta[i], want[i])
		}
	}
	if mp3["id3v2_version"] != 4 {
		t.Fatalf("id3v2_version = %v, want 4", mp3["id3v2_version"])
	}

	opus, err := transcodeKwArgs(source, TranscodeOptions{
		Format:     atypes.FormatOPUS,
		Bitrate:    atypes.Bitrate192,
		SampleRate: atypes.SampleRate48000,
	})
	if err != nil {
		t.Fatalf("opus: %v", err)
	}
	if _, ok := opus["id3v2_version"]; ok {
		t.Fatal("opus muxer should not set id3v2_version")
	}
	opusMeta, ok := opus["metadata"].([]string)
	if !ok {
		t.Fatal("opus should pass the same title/artist/album metadata")
	}
	if len(opusMeta) != len(want) {
		t.Fatalf("opus metadata = %v, want %v", opusMeta, want)
	}
	for i := range want {
		if opusMeta[i] != want[i] {
			t.Fatalf("opus metadata[%d] = %q, want %q", i, opusMeta[i], want[i])
		}
	}
}

// TestTranscodeKwArgsEmbedsOpusCoverArt checks that Opus gets a Vorbis
// picture comment while MP3 does not.
func TestTranscodeKwArgsEmbedsOpusCoverArt(t *testing.T) {
	pic := tinyJPEG(t)
	source := &Metadata{
		Path:     "track.mp3",
		Duration: time.Minute,
		Title:    "O, Meile",
		Artwork:  &Artwork{Data: pic, MimeType: "image/jpeg", Width: 2, Height: 2},
	}

	mp3, err := transcodeKwArgs(source, TranscodeOptions{
		Format:     atypes.FormatMP3,
		Bitrate:    atypes.Bitrate128,
		SampleRate: atypes.SampleRate44100,
	})
	if err != nil {
		t.Fatalf("mp3: %v", err)
	}
	for _, item := range mp3["metadata"].([]string) {
		if strings.HasPrefix(item, "METADATA_BLOCK_PICTURE=") {
			t.Fatal("mp3 muxer should not take Vorbis picture comments")
		}
	}

	opus, err := transcodeKwArgs(source, TranscodeOptions{
		Format:     atypes.FormatOPUS,
		Bitrate:    atypes.Bitrate192,
		SampleRate: atypes.SampleRate48000,
	})
	if err != nil {
		t.Fatalf("opus: %v", err)
	}
	const pictureKey = "METADATA_BLOCK_PICTURE="
	var picture string
	for _, item := range opus["metadata"].([]string) {
		if strings.HasPrefix(item, pictureKey) {
			picture = strings.TrimPrefix(item, pictureKey)
		}
	}
	if picture == "" {
		t.Fatal("opus should write METADATA_BLOCK_PICTURE")
	}
	if picture != vorbisPicture(source.Artwork) {
		t.Fatal("METADATA_BLOCK_PICTURE should come from flacpicture")
	}
}

// TestTranscodeKwArgsRejectsCopy checks that Opus always uses libopus and
// that unsupported sample rates are coerced to 48 kHz.
func TestTranscodeKwArgsRejectsCopy(t *testing.T) {
	source := &Metadata{Path: "track.mp3", Duration: time.Minute}
	kwargs, err := transcodeKwArgs(source, TranscodeOptions{
		Format:     atypes.FormatOPUS,
		Bitrate:    atypes.Bitrate192,
		SampleRate: atypes.SampleRate44100,
	})
	if err != nil {
		t.Fatalf("transcodeKwArgs: %v", err)
	}
	if kwargs["c:a"] == "copy" {
		t.Fatal("expected a real encoder, not copy")
	}
	if kwargs["c:a"] != "libopus" {
		t.Fatalf("c:a = %v, want libopus", kwargs["c:a"])
	}
	if kwargs["f"] != "opus" {
		t.Fatalf("f = %v, want opus", kwargs["f"])
	}
	if kwargs["ar"] != 48000 {
		t.Fatalf("ar = %v, want 48000 (libopus cannot encode 44100)", kwargs["ar"])
	}
	if kwargs["ss"] != "0.000000" {
		t.Fatalf("ss = %v, want 0.000000", kwargs["ss"])
	}
	if kwargs["to"] != "60.000000" {
		t.Fatalf("to = %v, want 60.000000", kwargs["to"])
	}
}

// tinyJPEG returns a 2×2 JPEG used as embedded cover art in tests.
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
