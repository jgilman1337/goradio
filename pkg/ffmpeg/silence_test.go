package ffmpeg

import (
	"testing"
	"time"
)

// TestParseBoundarySilenceTrailingUsesSilenceStart checks that trailing
// silence is recorded as the last silence_start, not the file end.
func TestParseBoundarySilenceTrailingUsesSilenceStart(t *testing.T) {
	output := "" +
		"[silencedetect @ 0] silence_start: 0\n" +
		"[silencedetect @ 0] silence_end: 0.79 | silence_duration: 0.79\n" +
		"[silencedetect @ 0] silence_start: 173.276\n" +
		"[silencedetect @ 0] silence_end: 178.875 | silence_duration: 5.599\n"

	params := &SilenceParams{
		Threshold:        "-70dB",
		MinimumSilence:   time.Second,
		SilenceTolerance: 250 * time.Millisecond,
	}
	got := parseBoundarySilence(output, 178875*time.Millisecond, params)

	if got.SilenceStart != durationFromSeconds(0.79) {
		t.Fatalf("SilenceStart = %s, want %s", got.SilenceStart, durationFromSeconds(0.79))
	}
	if got.SilenceEnd != durationFromSeconds(173.276) {
		t.Fatalf("SilenceEnd = %s, want %s (trailing start, not file end)", got.SilenceEnd, durationFromSeconds(173.276))
	}
}

// TestParseBoundarySilenceIgnoresMidSongGaps checks that interior quiet
// stretches are not treated as leading or trailing silence.
func TestParseBoundarySilenceIgnoresMidSongGaps(t *testing.T) {
	output := "" +
		"[silencedetect @ 0] silence_start: 125.0\n" +
		"[silencedetect @ 0] silence_end: 130.0 | silence_duration: 5.0\n"

	params := DefaultSilenceParams()
	got := parseBoundarySilence(output, 172*time.Second, params)

	if got.SilenceStart != 0 {
		t.Fatalf("SilenceStart = %s, want 0 (no leading silence)", got.SilenceStart)
	}
	if got.SilenceEnd != 0 {
		t.Fatalf("SilenceEnd = %s, want 0 (gap is not trailing)", got.SilenceEnd)
	}
}

// TestParseBoundarySilenceEOFWithoutEnd checks that a silence_start without
// a matching silence_end is treated as trailing silence through EOF.
func TestParseBoundarySilenceEOFWithoutEnd(t *testing.T) {
	output := "[silencedetect @ 0] silence_start: 170.5\n"
	got := parseBoundarySilence(output, 175*time.Second, DefaultSilenceParams())
	if got.SilenceEnd != durationFromSeconds(170.5) {
		t.Fatalf("SilenceEnd = %s, want %s", got.SilenceEnd, durationFromSeconds(170.5))
	}
}

// TestPlayableDurationSkipsTrailingSilence checks that playable length
// ends where trailing silence begins.
func TestPlayableDurationSkipsTrailingSilence(t *testing.T) {
	song := &Metadata{
		Duration: 178 * time.Second,
		Silence:  &Silence{SilenceEnd: 175 * time.Second},
	}
	if got := song.PlayableDuration(); got != 175*time.Second {
		t.Fatalf("PlayableDuration() = %s, want 175s", got)
	}
}

// TestPlayableDurationSkipsLeadingAndTrailingSilence checks that both
// boundaries are subtracted from playable length.
func TestPlayableDurationSkipsLeadingAndTrailingSilence(t *testing.T) {
	song := &Metadata{
		Duration: time.Minute,
		Silence: &Silence{
			SilenceStart: 2 * time.Second,
			SilenceEnd:   50 * time.Second,
		},
	}
	if got := song.PlayableDuration(); got != 48*time.Second {
		t.Fatalf("PlayableDuration() = %s, want 48s", got)
	}
}

// TestPlayableDurationWithoutSilence checks that a file with no silence
// report uses the full container duration.
func TestPlayableDurationWithoutSilence(t *testing.T) {
	song := &Metadata{Duration: time.Minute}
	if got := song.PlayableDuration(); got != time.Minute {
		t.Fatalf("PlayableDuration() = %s, want 1m", got)
	}
}
