package ffmpeg

import (
	"testing"
	"time"

	"github.com/jgilman1337/goradio/pkg/atypes"
)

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
}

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
