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
	if kwargs["id3v2_version"] != 0 {
		t.Fatalf("id3v2_version = %v, want 0 (no live TLEN tag)", kwargs["id3v2_version"])
	}
	if kwargs["write_xing"] != 0 {
		t.Fatalf("write_xing = %v, want 0 (no finite duration header)", kwargs["write_xing"])
	}
	if kwargs["abr"] != 0 {
		t.Fatalf("abr = %v, want 0 (CBR)", kwargs["abr"])
	}
	if kwargs["reservoir"] != 0 {
		t.Fatalf("reservoir = %v, want 0 (strict CBR)", kwargs["reservoir"])
	}
	if _, ok := kwargs["metadata"]; ok {
		t.Fatalf("metadata = %v, want omitted when there are no live tags", kwargs["metadata"])
	}
}

// TestTranscodeKwArgsAddsStartOffsetIntoAudibleWindow seeks late-joining
// mounts to the shared playhead inside the silence-trimmed region.
func TestTranscodeKwArgsAddsStartOffsetIntoAudibleWindow(t *testing.T) {
	source := &Metadata{
		Path:     "track.mp3",
		Duration: 180 * time.Second,
		Silence: &Silence{
			SilenceStart: time.Second,
			SilenceEnd:   170 * time.Second,
		},
	}
	kwargs, err := transcodeKwArgs(source, TranscodeOptions{
		Format:      atypes.FormatMP3,
		Bitrate:     atypes.Bitrate128,
		SampleRate:  atypes.SampleRate44100,
		StartOffset: 30 * time.Second,
	})
	if err != nil {
		t.Fatalf("transcodeKwArgs: %v", err)
	}
	if kwargs["ss"] != "31.000000" {
		t.Fatalf("ss = %v, want 31.000000 (silence start + playhead)", kwargs["ss"])
	}
	if kwargs["to"] != "170.000000" {
		t.Fatalf("to = %v, want 170.000000", kwargs["to"])
	}
}

// TestTranscodeKwArgsSpeedsAudioWithAtempo checks that 1.25x shortens the
// heard window and seeks the source by the sped-up playhead.
func TestTranscodeKwArgsSpeedsAudioWithAtempo(t *testing.T) {
	source := &Metadata{
		Path:          "track.mp3",
		Duration:      125 * time.Second,
		PlaybackSpeed: 1.25,
	}
	if got := source.PlayableDuration(); got != 100*time.Second {
		t.Fatalf("playable = %s, want 100s", got)
	}
	kwargs, err := transcodeKwArgs(source, TranscodeOptions{
		Format:      atypes.FormatMP3,
		Bitrate:     atypes.Bitrate128,
		SampleRate:  atypes.SampleRate44100,
		StartOffset: 10 * time.Second,
	})
	if err != nil {
		t.Fatalf("transcodeKwArgs: %v", err)
	}
	if kwargs["af"] != "atempo=1.25" {
		t.Fatalf("af = %v, want atempo=1.25", kwargs["af"])
	}
	if kwargs["ss"] != "12.500000" {
		t.Fatalf("ss = %v, want 12.500000", kwargs["ss"])
	}
}

// TestTranscodeKwArgsUsesCBRForAllFormats locks MP3, AAC, and Opus to
// constant bitrate so listener bytes match the configured kbps.
func TestTranscodeKwArgsUsesCBRForAllFormats(t *testing.T) {
	source := &Metadata{Path: "track.mp3", Duration: time.Minute}

	mp3, err := transcodeKwArgs(source, TranscodeOptions{
		Format:     atypes.FormatMP3,
		Bitrate:    atypes.Bitrate192,
		SampleRate: atypes.SampleRate44100,
	})
	if err != nil {
		t.Fatalf("mp3: %v", err)
	}
	if mp3["b:a"] != "192k" {
		t.Fatalf("mp3 b:a = %v, want 192k", mp3["b:a"])
	}
	if mp3["abr"] != 0 || mp3["reservoir"] != 0 {
		t.Fatalf("mp3 abr=%v reservoir=%v, want 0,0", mp3["abr"], mp3["reservoir"])
	}

	aac, err := transcodeKwArgs(source, TranscodeOptions{
		Format:     atypes.FormatAAC,
		Bitrate:    atypes.Bitrate192,
		SampleRate: atypes.SampleRate44100,
	})
	if err != nil {
		t.Fatalf("aac: %v", err)
	}
	if aac["b:a"] != "214k" {
		t.Fatalf("aac b:a = %v, want 214k (native AAC compensation for 192)", aac["b:a"])
	}
	if aac["aac_coder"] != "twoloop" {
		t.Fatalf("aac_coder = %v, want twoloop", aac["aac_coder"])
	}
	if aac["minrate"] != "214k" || aac["maxrate"] != "214k" || aac["bufsize"] != "214k" {
		t.Fatalf("aac min/max/buf = %v/%v/%v, want 214k", aac["minrate"], aac["maxrate"], aac["bufsize"])
	}

	opus, err := transcodeKwArgs(source, TranscodeOptions{
		Format:     atypes.FormatOPUS,
		Bitrate:    atypes.Bitrate192,
		SampleRate: atypes.SampleRate48000,
	})
	if err != nil {
		t.Fatalf("opus: %v", err)
	}
	if opus["b:a"] != "192k" {
		t.Fatalf("opus b:a = %v, want 192k", opus["b:a"])
	}
	if opus["vbr"] != "off" {
		t.Fatalf("opus vbr = %v, want off", opus["vbr"])
	}
	if opus["application"] != "audio" {
		t.Fatalf("opus application = %v, want audio", opus["application"])
	}
}

// TestSongMetadataArgsOmitsDurationForLiveEncode keeps finite length out of
// FFmpeg tags so live MP3/AAC/Opus bodies are not advertised as files.
func TestSongMetadataArgsOmitsDurationForLiveEncode(t *testing.T) {
	source := &Metadata{
		Duration: 180 * time.Second,
		Silence: &Silence{
			SilenceStart: 2 * time.Second,
			SilenceEnd:   50 * time.Second,
		},
	}
	for _, format := range []atypes.Format{atypes.FormatAAC, atypes.FormatMP3, atypes.FormatOPUS} {
		for _, item := range songMetadataArgs(source, format) {
			if strings.HasPrefix(item, "duration=") {
				t.Fatalf("%s live metadata must not include duration, got %q", format, item)
			}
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
	}
	if len(meta) != len(want) {
		t.Fatalf("metadata = %v, want %v", meta, want)
	}
	for i := range want {
		if meta[i] != want[i] {
			t.Fatalf("metadata[%d] = %q, want %q", i, meta[i], want[i])
		}
	}
	if mp3["id3v2_version"] != 0 {
		t.Fatalf("id3v2_version = %v, want 0", mp3["id3v2_version"])
	}
	if mp3["write_xing"] != 0 {
		t.Fatalf("write_xing = %v, want 0", mp3["write_xing"])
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

// TestTranscodeKwArgsOmitsLiveCoverArt checks that neither MP3 nor the live
// Opus encode writes METADATA_BLOCK_PICTURE into FFmpeg stdout.
func TestTranscodeKwArgsOmitsLiveCoverArt(t *testing.T) {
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
	for _, item := range opus["metadata"].([]string) {
		if strings.HasPrefix(item, "METADATA_BLOCK_PICTURE=") {
			t.Fatal("live opus encode must not write METADATA_BLOCK_PICTURE")
		}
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
	if kwargs["vbr"] != "off" {
		t.Fatalf("vbr = %v, want off", kwargs["vbr"])
	}
	if kwargs["application"] != "audio" {
		t.Fatalf("application = %v, want audio", kwargs["application"])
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
