package ffmpeg

import (
	"encoding/json"
	"testing"
	"time"
)

// TestMetadataJSONUsesMilliseconds verifies that public JSON does not expose
// time.Duration's internal nanosecond representation.
func TestMetadataJSONUsesMilliseconds(t *testing.T) {
	metadata := Metadata{
		Duration: 210*time.Second + 80*time.Millisecond,
		Silence: &Silence{
			SilenceStart:     250 * time.Millisecond,
			SilenceEnd:       207*time.Second + 813*time.Millisecond,
			OriginalDuration: 210*time.Second + 80*time.Millisecond,
		},
	}

	data, err := json.Marshal(metadata)
	if err != nil {
		t.Fatalf("marshal metadata: %v", err)
	}

	var got map[string]any
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatalf("decode metadata JSON: %v", err)
	}

	if got["duration_ms"] != float64(207563) {
		t.Fatalf("duration_ms = %v, want 207563", got["duration_ms"])
	}
	if _, ok := got["duration"]; ok {
		t.Fatal("JSON should not expose raw duration nanoseconds")
	}

	silence, ok := got["silence"].(map[string]any)
	if !ok {
		t.Fatalf("silence = %v, want object", got["silence"])
	}
	if silence["silence_start_ms"] != float64(250) {
		t.Fatalf("silence_start_ms = %v, want 250", silence["silence_start_ms"])
	}
	if silence["silence_end_ms"] != float64(207813) {
		t.Fatalf("silence_end_ms = %v, want 207813", silence["silence_end_ms"])
	}
	if silence["original_duration_ms"] != float64(210080) {
		t.Fatalf("original_duration_ms = %v, want 210080", silence["original_duration_ms"])
	}

	var roundTrip Metadata
	if err := json.Unmarshal(data, &roundTrip); err != nil {
		t.Fatalf("unmarshal metadata: %v", err)
	}
	if roundTrip.Silence == nil {
		t.Fatal("round-trip silence is nil")
	}
	if roundTrip.Silence.OriginalDuration != 210*time.Second+80*time.Millisecond {
		t.Fatalf("round-trip original duration = %v, want %v", roundTrip.Silence.OriginalDuration, 210*time.Second+80*time.Millisecond)
	}
	if roundTrip.Duration != 210*time.Second+80*time.Millisecond {
		t.Fatalf("round-trip source duration = %v, want %v", roundTrip.Duration, 210*time.Second+80*time.Millisecond)
	}
}

// TestMetadataJSONOmitsEmptySilence verifies zero boundary values do not
// create an empty silence object in listener-facing JSON.
func TestMetadataJSONOmitsEmptySilence(t *testing.T) {
	data, err := json.Marshal(Metadata{
		Duration: time.Minute,
		Silence:  &Silence{},
	})
	if err != nil {
		t.Fatalf("marshal metadata: %v", err)
	}

	var got map[string]any
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatalf("decode metadata JSON: %v", err)
	}
	if _, ok := got["silence"]; ok {
		t.Fatalf("silence = %v, want field omitted", got["silence"])
	}
}
