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
			SilenceStart: 250 * time.Millisecond,
			SilenceEnd:   207*time.Second + 813*time.Millisecond,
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

	if got["duration_ms"] != float64(210080) {
		t.Fatalf("duration_ms = %v, want 210080", got["duration_ms"])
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
}
